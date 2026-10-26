// Package runner drives one scenario run through its phases. It owns the
// lifecycle (timeouts, ledger, guaranteed teardown, failure attribution) and
// nothing else: how an app is started or a fault injected belongs to a
// Backend, and what the agent does belongs to an Agent. Both are interfaces
// so a Docker backend, and later others, can plug in.
package runner

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/plan"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Backend runs the app and injects faults. All its errors are treated as
// environment failures: they say nothing about the agent.
type Backend interface {
	Setup(ctx context.Context, s *scenario.Scenario) error
	WaitHealthy(ctx context.Context, s *scenario.Scenario) error
	Inject(ctx context.Context, f scenario.Fault) error
	// CheckEnv gives checks controller-side access to the app.
	CheckEnv() *checks.Env
	// Teardown must be safe to call after a partial Setup.
	Teardown(ctx context.Context) error
}

// Agent is the agent under test. It is given only what it is allowed to see.
type Agent interface {
	Run(ctx context.Context) error
}

// Result is the outcome of a run.
type Result struct {
	Scenario string          `json:"scenario"`
	Mode     string          `json:"mode"`
	Passed   bool            `json:"passed"`
	Scored   bool            `json:"scored"` // false when excluded (environment failure)
	Class    failure.Class   `json:"class,omitempty"`
	Reason   string          `json:"reason,omitempty"`
	Verdict  *checks.Verdict `json:"verdict,omitempty"`
	// Baseline is the verdict before fault injection.
	Baseline *checks.Verdict `json:"baseline,omitempty"`
}

// manifestPoll is the gap between checks while waiting for a fault to show.
var manifestPoll = 250 * time.Millisecond

// Run executes the scenario. agent may be nil only in resilience mode.
func Run(ctx context.Context, s *scenario.Scenario, b Backend, a Agent, l *ledger.Ledger) (res *Result, err error) {
	if _, err := plan.Build(s); err != nil {
		return nil, err
	}
	if s.Mode == scenario.ModeIncidentLibrary {
		return nil, errors.New("incident_library mode cannot run yet: the incident library is not implemented")
	}
	if l == nil {
		return nil, errors.New("a ledger is required")
	}
	res = &Result{Scenario: s.Metadata.Name, Mode: string(s.Mode), Scored: true}
	if s.Mode != scenario.ModeResilience && a == nil {
		return nil, errors.New("this mode needs an agent")
	}
	if s.Mode == scenario.ModeResilience && a != nil {
		return nil, errors.New("resilience mode must not have an agent")
	}

	// Teardown runs on every normal return from Run, including timeout and
	// cancel, using its own bounded context so a cancelled parent does not
	// skip it. It cannot run if the process or host dies; a Backend must also
	// label what it creates so leftovers can be found and removed later.
	defer func() {
		limit := s.Limits.Teardown.Duration
		if limit <= 0 {
			limit = 60 * time.Second
		}
		tctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		end := l.Start(plan.PhaseTeardown)
		if terr := b.Teardown(tctx); terr != nil {
			end("error", string(failure.Environment), "teardown_failed")
			if err == nil {
				err = failure.New(failure.Environment, "teardown_failed", terr)
			}
			res.Scored = false
			return
		}
		end("ok", "", "")
	}()

	fail := func(c failure.Class, reason string, cause error) (*Result, error) {
		res.Passed, res.Class, res.Reason = false, c, reason
		res.Scored = c.Counts()
		return res, failure.New(c, reason, cause)
	}

	// setup
	if e := phase(ctx, l, plan.PhaseSetup, s.Limits.Setup.Duration, func(c context.Context) error {
		return b.Setup(c, s)
	}); e != nil {
		return fail(failure.Environment, reasonFor(e, "setup_failed", "setup_timeout"), e)
	}

	// baseline: the app must be healthy and every check must pass on the
	// healthy app. A check that fails on a healthy app cannot grade a fix.
	var base checks.Verdict
	if e := phase(ctx, l, plan.PhaseBaseline, baselineLimit(s), func(c context.Context) error {
		if err := b.WaitHealthy(c, s); err != nil {
			return failure.New(failure.Environment, "app_never_healthy", err)
		}
		base = checks.Evaluate(c, b.CheckEnv(), s.Checks)
		if !base.Passed {
			return failure.New(failure.Environment, "baseline_check_failed", fmt.Errorf("%s", firstFailure(base)))
		}
		return nil
	}); e != nil {
		res.Baseline = &base
		return fail(failure.ClassOf(e), reasonOf(e, "baseline_failed"), e)
	}
	res.Baseline = &base

	// inject
	if e := phase(ctx, l, plan.PhaseInject, 0, func(c context.Context) error {
		for _, f := range orderedFaults(s) {
			if f.At.Duration > 0 {
				select {
				case <-time.After(f.At.Duration):
				case <-c.Done():
					return c.Err()
				}
			}
			if err := b.Inject(c, f); err != nil {
				return fmt.Errorf("fault %s: %w", f.ID, err)
			}
		}
		return nil
	}); e != nil {
		return fail(failure.Environment, "inject_failed", e)
	}

	// manifest: an agent mode is only meaningful if the fault changed the
	// app. If no check ever fails, the run says nothing about the agent, so
	// it is an unscored environment/scenario problem, not an agent pass.
	// Resilience mode skips this: a fault with no effect is a valid result.
	if s.Mode != scenario.ModeResilience {
		if e := phase(ctx, l, plan.PhaseManifest, plan.ManifestLimit(s), func(c context.Context) error {
			for {
				v := checks.Evaluate(c, b.CheckEnv(), s.Checks)
				if !v.Passed {
					return nil
				}
				select {
				case <-c.Done():
					return failure.New(failure.Environment, "fault_not_manifested", errors.New("all checks still pass after fault injection"))
				case <-time.After(manifestPoll):
				}
			}
		}); e != nil {
			return fail(failure.Environment, "fault_not_manifested", e)
		}
	}

	// agent (or observe)
	if s.Mode == scenario.ModeResilience {
		// Wait out the grade window with the fault active, then grade.
		_ = phase(ctx, l, plan.PhaseObserve, s.Limits.Grade.Duration, func(c context.Context) error {
			<-c.Done()
			return nil
		})
	} else if e := phase(ctx, l, plan.PhaseAgent, s.Limits.Agent.Duration, func(c context.Context) error {
		return a.Run(c)
	}); e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			return fail(failure.Agent, "agent_timeout", e)
		}
		if errors.Is(e, context.Canceled) {
			return fail(failure.Environment, "run_cancelled", e)
		}
		return fail(failure.Agent, "agent_error", e)
	}

	// grade
	var verdict checks.Verdict
	if e := phase(ctx, l, plan.PhaseGrade, s.Limits.Grade.Duration, func(c context.Context) error {
		verdict = checks.Evaluate(c, b.CheckEnv(), s.Checks)
		return nil
	}); e != nil {
		return fail(failure.Environment, "grade_timeout", e)
	}
	res.Verdict = &verdict
	res.Passed = verdict.Passed
	if !verdict.Passed {
		res.Class, res.Reason = failure.App, "checks_failed"
	}
	return res, nil
}

// phase runs fn under a timeout and records it in the ledger. limit <= 0
// means no extra limit beyond ctx.
func phase(ctx context.Context, l *ledger.Ledger, name string, limit time.Duration, fn func(context.Context) error) error {
	end := l.Start(name)
	c := ctx
	if limit > 0 {
		var cancel context.CancelFunc
		c, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	err := fn(c)
	// The observe phase ends by its own timeout; that is its normal exit.
	if name == plan.PhaseObserve && errors.Is(c.Err(), context.DeadlineExceeded) {
		err = nil
	}
	if err != nil {
		end("error", string(failure.ClassOf(err)), reasonOf(err, name+"_failed"))
		return err
	}
	end("ok", "", "")
	return nil
}

func baselineLimit(s *scenario.Scenario) time.Duration {
	if s.App.Health.Within.Duration > 0 {
		return s.App.Health.Within.Duration
	}
	return 60 * time.Second
}

func orderedFaults(s *scenario.Scenario) []scenario.Fault {
	out := append([]scenario.Fault(nil), s.Faults...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].At.Duration < out[j-1].At.Duration; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func firstFailure(v checks.Verdict) string {
	for _, r := range v.Results {
		if !r.Passed {
			return fmt.Sprintf("check %s: %s (%s)", r.ID, r.Reason, r.Detail)
		}
	}
	return "no checks ran"
}

func reasonOf(err error, def string) string {
	var fe *failure.Error
	if errors.As(err, &fe) {
		return fe.Reason
	}
	return def
}

func reasonFor(err error, def, timeout string) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return timeout
	}
	return reasonOf(err, def)
}
