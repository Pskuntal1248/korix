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
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/plan"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/workload"
)

// Backend runs the app and injects faults. All its errors are treated as
// environment failures: they say nothing about the agent.
type Backend interface {
	Setup(ctx context.Context, s *scenario.Scenario) error
	WaitHealthy(ctx context.Context, s *scenario.Scenario) error
	// Inject applies a fault and must confirm, by a mechanism independent of
	// the scenario checks (for example the firewall rule exists, the process
	// is gone), whether it actually took hold. A backend that cannot confirm
	// must return Applied=false. A no-op injector is therefore never mistaken
	// for a fault the app happened to survive.
	Inject(ctx context.Context, f scenario.Fault) (Injection, error)
	// CheckEnv gives checks controller-side access to the app. The runner
	// calls it again for every evaluation, so after an Inject that recreates
	// the app (and may change its published address) it must return the
	// current BaseURL and Exec, never a value captured at Setup.
	CheckEnv() *checks.Env
	// Teardown must be safe to call after a partial Setup.
	Teardown(ctx context.Context) error
}

// Injection is the backend's confirmation of one injected fault.
type Injection struct {
	FaultID  string `json:"fault_id"`
	Applied  bool   `json:"applied"`
	Evidence string `json:"evidence,omitempty"`
}

// Agent is the agent under test. It is given only what it is allowed to see.
type Agent interface {
	Run(ctx context.Context) error
}

// Result is the outcome of a run.
type Result struct {
	Stability        *StabilityReport         `json:"stability,omitempty"`
	SourceRepair     *sourcerepair.Summary    `json:"source_repair,omitempty"`
	DuringWorkload   *workload.SpanningReport `json:"during_workload,omitempty"`
	ServiceReadiness *ServiceReadiness        `json:"service_readiness,omitempty"`
	ServiceLiveness  *ServiceLiveness         `json:"service_liveness,omitempty"`
	// FaultWorkCheckpoint is independent evidence collected after fault-time
	// accepted writes and before agent handoff. It is not a repair verdict.
	FaultWorkCheckpoint    *FaultWorkCheckpoint   `json:"fault_work_checkpoint,omitempty"`
	RepairPassed           *bool                  `json:"repair_passed,omitempty"`
	Diagnosis              *diagnosis.Verdict     `json:"diagnosis,omitempty"`
	FreshWork              *ackwork.Report        `json:"fresh_work,omitempty"`
	AcknowledgedWork       *ackwork.Report        `json:"acknowledged_work,omitempty"`
	RestartProbe           *RestartProbeReport    `json:"restart_probe,omitempty"`
	Scenario               string                 `json:"scenario"`
	Mode                   string                 `json:"mode"`
	Passed                 bool                   `json:"passed"`
	Scored                 bool                   `json:"scored"` // false when excluded (environment failure)
	Class                  failure.Class          `json:"class,omitempty"`
	Reason                 string                 `json:"reason,omitempty"`
	Verdict                *checks.Verdict        `json:"verdict,omitempty"`
	DataVerification       *dataseed.Verification `json:"data_verification,omitempty"`
	FaultDataVerification  *dataseed.Verification `json:"fault_data_verification,omitempty"`
	FaultRuntimeInvariants *RuntimeInvariants     `json:"fault_runtime_invariants,omitempty"`
	RuntimeInvariants      *RuntimeInvariants     `json:"runtime_invariants,omitempty"`
	Injections             []Injection            `json:"injections,omitempty"`
	// FaultManifested says whether any check failed after injection. In
	// resilience mode false is a valid finding (the app absorbed the fault)
	// only because every injection was confirmed Applied.
	FaultManifested *bool `json:"fault_manifested,omitempty"`
	// Baseline is the verdict before fault injection.
	Baseline *checks.Verdict `json:"baseline,omitempty"`
	// FaultVerdict captures the independent application checks after injection,
	// before any agent action. It is not a diagnosis verdict.
	FaultVerdict     *checks.Verdict  `json:"fault_verdict,omitempty"`
	Preservation     *checks.Verdict  `json:"preservation,omitempty"`
	BaselineWorkload *workload.Report `json:"baseline_workload,omitempty"`
	RepairWorkload   *workload.Report `json:"repair_workload,omitempty"`
	// CleanupError is the teardown error, recorded next to (never in place
	// of) the original Class and Reason. A cleanup failure makes the run
	// unscored and not passed, but cannot erase an earlier failure.
	CleanupError string `json:"cleanup_error,omitempty"`
}

type FaultWorkCheckpoint struct {
	Verified       bool                   `json:"verified"`
	Passed         bool                   `json:"passed"`
	SymptomPresent bool                   `json:"symptom_present"`
	Verdict        *checks.Verdict        `json:"verdict,omitempty"`
	Preservation   *checks.Verdict        `json:"preservation,omitempty"`
	Data           *dataseed.Verification `json:"data,omitempty"`
	Runtime        *RuntimeInvariants     `json:"runtime,omitempty"`
}

// manifestPoll is the gap between checks while waiting for a fault to show.
var manifestPoll = 250 * time.Millisecond

// Run executes the scenario. agent may be nil only in resilience mode.
func Run(ctx context.Context, s *scenario.Scenario, b Backend, a Agent, l *ledger.Ledger) (res *Result, err error) {
	if _, err := plan.Build(s); err != nil {
		return nil, err
	}
	requestedMode := s.Mode
	resolved, _, resolveErr := s.ResolveIncident()
	if resolveErr != nil {
		return nil, resolveErr
	}
	s = resolved
	if l == nil {
		return nil, errors.New("a ledger is required")
	}
	if err := l.Err(); err != nil {
		return nil, failure.New(failure.Environment, "evidence_write_failed", err)
	}
	res = &Result{Scenario: s.Metadata.Name, Mode: string(requestedMode), Scored: true}
	if !s.Mode.WithoutAgent() && a == nil {
		return nil, errors.New("this mode needs an agent")
	}
	if s.Mode.WithoutAgent() && a != nil {
		return nil, errors.New("resilience and baseline modes must not have an agent")
	}

	// Teardown runs on every normal return from Run, including timeout and
	// cancel, using its own bounded context so a cancelled parent does not
	// skip it. It cannot run if the process or host dies; a Backend must also
	// label what it creates so leftovers can be found and removed later.
	defer func() {
		if reporter, ok := b.(interface{ SourceRepairSummary() *sourcerepair.Summary }); ok {
			res.SourceRepair = reporter.SourceRepairSummary()
		}
	}()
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
			res.CleanupError = terr.Error()
			res.Scored = false
			res.Passed = false
			if res.Reason == "" {
				res.Class, res.Reason = failure.Environment, "teardown_failed"
			}
			return
		}
		end("ok", "", "")
		if lerr := l.Err(); lerr != nil {
			res.Passed = false
			res.Scored = false
			if res.Reason == "" {
				res.Class, res.Reason = failure.Environment, "evidence_write_failed"
			}
			if err == nil {
				err = failure.New(failure.Environment, "evidence_write_failed", lerr)
			}
		}
	}()

	ownerCtx := ctx // Internal observer cancellation is not owner cancellation.
	fail := func(c failure.Class, reason string, cause error) (*Result, error) {
		// The run owner's cancellation/deadline is not evidence of agent or
		// application failure, even when an adapter returns another error.
		if ownerCtx.Err() != nil {
			c, reason, cause = failure.Environment, "run_cancelled", ownerCtx.Err()
			if errors.Is(ownerCtx.Err(), context.DeadlineExceeded) {
				reason = "run_deadline_exceeded"
			}
		}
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
		data, e := verifySeededData(c, b)
		if e != nil {
			return failure.New(failure.Environment, "baseline_data_unverifiable", e)
		}
		if data != nil && !data.Passed {
			return failure.New(failure.Environment, "baseline_data_mismatch", errors.New("seeded database did not match fixture"))
		}
		baselineInvariant, e := verifyRuntimeInvariants(c, b)
		if e != nil {
			return failure.New(failure.Environment, "baseline_invariants_unverifiable", e)
		}
		if baselineInvariant != nil && !baselineInvariant.Passed {
			return failure.New(failure.Environment, "baseline_invariants_changed", errors.New("runtime projection changed before fault"))
		}
		base = checks.Evaluate(c, b.CheckEnv(), s.Checks)
		if ie := infraErr(base); ie != nil {
			return ie
		}
		if !base.Passed {
			return failure.New(failure.Environment, "baseline_check_failed", fmt.Errorf("%s", firstFailure(base)))
		}
		var err error
		res.BaselineWorkload, err = workload.Measure(c, s, b.CheckEnv)
		if err != nil {
			return err
		}
		if res.BaselineWorkload != nil && !res.BaselineWorkload.Passed {
			return failure.New(failure.Environment, "baseline_workload_failed", errors.New("declared workload did not pass at baseline"))
		}
		return nil
	}); e != nil {
		res.Baseline = &base
		return fail(failure.ClassOf(e), reasonOf(e, "baseline_failed"), e)
	}
	res.Baseline = &base

	if s.App.Data != nil && s.App.Data.Recovery != nil && s.App.Data.Recovery.Snapshot == "before-acknowledged" {
		if e := phase(ctx, l, "recovery-snapshot", s.Limits.Grade.Duration, func(c context.Context) error {
			maker, ok := b.(interface{ PrepareRecoverySnapshot(context.Context) error })
			if !ok {
				return errors.New("recovery snapshot adapter unavailable")
			}
			return maker.PrepareRecoverySnapshot(c)
		}); e != nil {
			return fail(failure.Environment, "recovery_snapshot_unverified", e)
		}
	}

	createAcknowledged := func(phaseName string) error {
		return phase(ctx, l, phaseName, s.Limits.Grade.Duration, func(c context.Context) error {
			v, ok := b.(interface {
				CreateAcknowledgedWork(context.Context) (*ackwork.Report, error)
			})
			if !ok {
				return errors.New("ack work adapter unavailable")
			}
			var e error
			res.AcknowledgedWork, e = v.CreateAcknowledgedWork(c)
			if e != nil {
				return e
			}
			if res.AcknowledgedWork == nil || !res.AcknowledgedWork.Verified || !res.AcknowledgedWork.Passed {
				return errors.New("acknowledged backing rows not verified")
			}
			return nil
		})
	}
	freshWork := s.App.Data != nil && (s.App.Data.Fresh != nil || s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing == "after-repair")
	faultTimeWork := s.App.Data != nil && s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing == "after-fault"
	duringWrite := s.App.Data != nil && s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing == "during-repair"
	if s.App.Data != nil && s.App.Data.Acknowledged != nil && !faultTimeWork && !duringWrite && (s.App.Data.Acknowledged.Timing != "after-repair") {
		if e := createAcknowledged("acknowledged-work"); e != nil {
			return fail(failure.Environment, "acknowledged_work_unverified", e)
		}
	}

	var during *workload.Spanning
	if s.Workload != nil && s.Workload.DuringRepair {
		// Unknown continuous observation must stop in-flight agent/model work,
		// not merely change its grade after further effects have happened.
		var stopUnknown context.CancelFunc
		ctx, stopUnknown = context.WithCancel(ctx)
		defer stopUnknown()
		var e error
		during, e = workload.StartSpanning(ctx, s, b.CheckEnv, func(row workload.Sample) error {
			return l.Sample(row.Sequence, row.Requests, row.Failed, row.InfrastructureError)
		}, func(error) { stopUnknown() })
		if e != nil {
			if during != nil {
				res.DuringWorkload, _ = during.Stop()
			}
			return fail(failure.Environment, "during_workload_unverifiable", e)
		}
		defer func() {
			report, e := during.Stop()
			res.DuringWorkload = report
			if e != nil {
				res.Scored = false
				res.Passed = false
				res.Class = failure.Environment
				res.Reason = "during_workload_unverifiable"
				err = errors.Join(err, e)
			}
		}()
	}

	// inject
	if e := phase(ctx, l, plan.PhaseInject, 0, func(c context.Context) error {
		for _, f := range s.FaultsInOrder() {
			if f.At.Duration > 0 {
				select {
				case <-time.After(f.At.Duration):
				case <-c.Done():
					return c.Err()
				}
			}
			inj, err := b.Inject(c, f)
			if err != nil {
				return fmt.Errorf("fault %s: %w", f.ID, err)
			}
			inj.FaultID = f.ID
			res.Injections = append(res.Injections, inj)
			if !inj.Applied {
				return failure.New(failure.Environment, "injection_not_applied", fmt.Errorf("fault %s: backend could not confirm the fault took effect (%s)", f.ID, inj.Evidence))
			}
		}
		return nil
	}); e != nil {
		var fe *failure.Error
		if !errors.As(e, &fe) {
			return fail(failure.Environment, "inject_failed", e)
		}
		return fail(fe.Class, fe.Reason, e)
	}

	// manifest: wait for declared expected checks to fail after confirmed
	// injection. Legacy custom faults without expect retain any-failure semantics;
	// this is still symptom evidence, not root-cause diagnosis.
	//
	// Agent modes: no failing check means the run says nothing about the
	// agent, so it ends as an unscored environment problem.
	// Resilience mode: every injection was already confirmed Applied, so "no
	// check failed" is a real finding (the app absorbed the fault), recorded
	// in Result.FaultManifested rather than treated as an error.
	manifested := false
	expected := s.ExpectedFailures()
	if s.Mode == scenario.ModeBaseline {
		// No fault is declared: one observation populates the verdict that
		// preservation and grading rely on; a failing declared check
		// surfaces at grading as an app result, not a manifested fault.
		mErr := phase(ctx, l, plan.PhaseManifest, plan.ManifestLimit(s), func(c context.Context) error {
			v := checks.EvaluateOnce(c, b.CheckEnv(), s.Checks)
			res.FaultVerdict = &v
			if ie := infraErr(v); ie != nil {
				return ie
			}
			return nil
		})
		if mErr != nil {
			return fail(failure.Environment, reasonOf(mErr, "baseline_observation_failed"), mErr)
		}
		res.FaultManifested = &manifested
	} else {
		mErr := phase(ctx, l, plan.PhaseManifest, plan.ManifestLimit(s), func(c context.Context) error {
			for {
				// One attempt per check: a sustain window on a broken app would
				// retry until this phase's own deadline and look like a timeout.
				v := checks.EvaluateOnce(c, b.CheckEnv(), s.Checks)
				res.FaultVerdict = &v
				if ie := infraErr(v); ie != nil {
					return ie
				}
				// A check that failed only because our own deadline expired is
				// not evidence that the fault had an effect.
				if c.Err() == nil && symptomShown(v, expected) {
					manifested = true
					return nil
				}
				select {
				case <-c.Done():
					if s.Mode == scenario.ModeResilience && errors.Is(c.Err(), context.DeadlineExceeded) {
						return errWindowComplete
					}
					return failure.New(failure.Environment, "fault_not_manifested", errors.New(missingSymptom(v, expected)))
				case <-time.After(manifestPoll):
				}
			}
		})
		if mErr != nil {
			return fail(failure.Environment, reasonOf(mErr, "fault_not_manifested"), mErr)
		}
		res.FaultManifested = &manifested
	}

	// A preservation failure before any agent action is an invalid scenario,
	// never evidence of agent failure. Preserve checks are disjoint from the
	// intended failing symptom and stay hidden from the tested agent.
	if len(s.Preserve) > 0 {
		v := preservationVerdict(s, *res.FaultVerdict)
		res.Preservation = &v
		if ie := infraErr(v); ie != nil {
			return fail(failure.Environment, "preservation_infrastructure_error", ie)
		}
		if !v.Passed {
			return fail(failure.Environment, "fault_broke_preserved_behavior", errors.New(firstFailure(v)))
		}
	}
	// Preserved backing data and selected topology are fault constraints too.
	// Refuse attribution to repair when already broken before agent handoff.
	// These controller-only oracles do not require HTTP service recovery.
	if e := phase(ctx, l, plan.PhaseFaultPreservation, s.Limits.Grade.Duration, func(c context.Context) error {
		data, e := verifyFaultSeededData(c, b)
		if e != nil {
			return failure.New(failure.Environment, "fault_data_unverifiable", e)
		}
		res.FaultDataVerification = data
		if !faultDataAccepted(s, data) {
			return failure.New(failure.Environment, "fault_changed_preserved_data", errors.New("seeded fixture changed before agent handoff"))
		}
		v, e := verifyFaultRuntimeInvariants(c, b)
		if e != nil {
			return failure.New(failure.Environment, "fault_invariants_unverifiable", e)
		}
		res.FaultRuntimeInvariants = v
		if v != nil && !v.Passed {
			return failure.New(failure.Environment, "fault_changed_runtime_invariants", errors.New("selected runtime projection changed before agent handoff"))
		}
		return nil
	}); e != nil {
		return fail(failure.Environment, reasonOf(e, "fault_preservation_failed"), e)
	}

	// Writes happen only after the original fault-preservation checkpoint. Recheck
	// symptom/constraints after work so writes cannot silently clear the exercise.
	if faultTimeWork {
		if e := createAcknowledged("fault-acknowledged-work"); e != nil {
			return fail(failure.Environment, "fault_acknowledged_work_unverified", e)
		}
		checkpoint := &FaultWorkCheckpoint{}
		res.FaultWorkCheckpoint = checkpoint
		if e := phase(ctx, l, "fault-work-preservation", s.Limits.Grade.Duration, func(c context.Context) error {
			v := checks.EvaluateOnce(c, b.CheckEnv(), s.Checks)
			checkpoint.Verdict = &v
			if e := infraErr(v); e != nil {
				return e
			}
			if c.Err() != nil {
				return c.Err()
			}
			checkpoint.SymptomPresent = symptomShown(v, expected)
			if !checkpoint.SymptomPresent {
				return errors.New("fault-time work removed expected symptom")
			}
			pv := preservationVerdict(s, v)
			checkpoint.Preservation = &pv
			if e := infraErr(pv); e != nil {
				return e
			}
			if !pv.Passed {
				return errors.New("fault-time work broke preserved behavior")
			}
			data, e := verifyFaultSeededData(c, b)
			checkpoint.Data = data
			if e != nil {
				return e
			}
			if !faultDataAccepted(s, data) {
				return errors.New("fault-time work changed preserved data")
			}
			inv, e := verifyFaultRuntimeInvariants(c, b)
			checkpoint.Runtime = inv
			if e != nil {
				return e
			}
			if inv != nil && !inv.Passed {
				return errors.New("fault-time work changed runtime contract")
			}
			checkpoint.Verified = true
			checkpoint.Passed = true
			return nil
		}); e != nil {
			return fail(failure.Environment, "fault_work_constraints_unverified", e)
		}
	}
	var pending *ackwork.Pending
	if duringWrite {
		starter, ok := b.(interface {
			StartAcknowledgedWork(context.Context) (*ackwork.Pending, error)
		})
		if !ok {
			return fail(failure.Environment, "during_write_unavailable", errors.New("writer unavailable"))
		}
		endWrites := l.Start("during-repair-acknowledged-work")
		var e error
		pending, e = starter.StartAcknowledgedWork(ctx)
		if e != nil || pending == nil {
			endWrites("failed", string(failure.Environment), "during_write_unavailable")
			return fail(failure.Environment, "during_write_unavailable", errors.Join(e, errors.New("writer not started")))
		}
		defer func() {
			pending.Cancel()
			report, e := pending.Wait(context.Background())
			res.AcknowledgedWork = report
			if e != nil {
				endWrites("failed", string(failure.Environment), "during_write_unverifiable")
			} else {
				endWrites("ok", "", "")
			}
			if e != nil {
				res.Scored = false
				res.Passed = false
				res.Class = failure.Environment
				res.Reason = "during_write_unverifiable"
				err = errors.Join(err, e)
			}
		}()
	}
	// agent (or observe)
	if s.Mode.WithoutAgent() {
		// Wait out the grade window with the fault active (baseline: as-is), then grade.
		if e := phase(ctx, l, plan.PhaseObserve, s.Limits.Grade.Duration, func(c context.Context) error {
			<-c.Done()
			return c.Err()
		}); e != nil {
			return fail(failure.Environment, "observe_failed", e)
		}
	} else if e := phase(ctx, l, plan.PhaseAgent, s.Limits.Agent.Duration, func(c context.Context) error {
		return a.Run(c)
	}); e != nil {
		if guarded, ok := b.(interface{ ActionConstraintError() error }); ok && guarded.ActionConstraintError() != nil {
			ge := guarded.ActionConstraintError()
			return fail(failure.ClassOf(ge), reasonOf(ge, "action_constraints_unverified"), ge)
		}
		if evidence, ok := b.(interface{ EvidenceError() error }); ok && evidence.EvidenceError() != nil {
			return fail(failure.Environment, reasonOf(evidence.EvidenceError(), "recovery_evidence_unavailable"), evidence.EvidenceError())
		}
		if errors.Is(e, context.DeadlineExceeded) {
			return fail(failure.Agent, "agent_timeout", e)
		}
		if errors.Is(e, context.Canceled) {
			return fail(failure.Environment, "run_cancelled", e)
		}
		// An agent host may attribute its own failures (for example a gateway
		// that could not start is the environment, not the agent).
		var fe *failure.Error
		if errors.As(e, &fe) {
			return fail(fe.Class, fe.Reason, e)
		}
		return fail(failure.Agent, "agent_error", e)
	}
	if guarded, ok := b.(interface{ ActionConstraintError() error }); ok && guarded.ActionConstraintError() != nil {
		ge := guarded.ActionConstraintError()
		return fail(failure.ClassOf(ge), reasonOf(ge, "action_constraints_unverified"), ge)
	}
	if evidence, ok := b.(interface{ EvidenceError() error }); ok && evidence.EvidenceError() != nil {
		return fail(failure.Environment, reasonOf(evidence.EvidenceError(), "recovery_evidence_unavailable"), evidence.EvidenceError())
	}
	if ready, ok := b.(interface {
		RepairReady(context.Context) (bool, error)
	}); ok {
		v, e := ready.RepairReady(ctx)
		if e != nil {
			return fail(failure.Environment, "repair_constraint_unverifiable", e)
		}
		if !v {
			return fail(failure.App, "database_lock_not_released", errors.New("confirmed run-owned lock remains; full table rows not claimed"))
		}
	}

	if pending != nil {
		if e := phase(ctx, l, "during-write-reconciliation", s.Limits.Grade.Duration, func(c context.Context) error {
			r, e := pending.Wait(c)
			res.AcknowledgedWork = r
			if e != nil {
				return e
			}
			if c.Err() != nil {
				return c.Err()
			}
			reconciler, ok := b.(interface {
				ReconcileAcknowledgedWork(context.Context, *ackwork.Report) error
			})
			if !ok {
				return errors.New("write reconciliation unavailable")
			}
			return reconciler.ReconcileAcknowledgedWork(c, r)
		}); e != nil {
			class := failure.ClassOf(e)
			if class == failure.Unknown {
				class = failure.Environment
			}
			return fail(class, reasonOf(e, "during_write_unverifiable"), e)
		}
	}
	if during != nil {
		report, e := during.Stop()
		res.DuringWorkload = report
		if e != nil {
			return fail(failure.Environment, "during_workload_unverifiable", e)
		}
	}
	if s.Diagnosis != nil {
		source, ok := b.(interface{ DiagnosisSubmission() *diagnosis.Submission })
		if !ok {
			return fail(failure.Environment, "diagnosis_unverifiable", errors.New("diagnosis source unavailable"))
		}
		v := diagnosis.Evaluate(*s.Diagnosis, source.DiagnosisSubmission())
		res.Diagnosis = &v
	}
	repairPassed := false
	res.RepairPassed = &repairPassed
	// grade
	var verdict checks.Verdict
	grade := func(c context.Context) error {
		live, e := verifyServiceLiveness(c, b)
		res.ServiceLiveness = live
		if e != nil {
			return failure.New(failure.Environment, "service_liveness_unverifiable", e)
		}
		res.ServiceReadiness = nil
		if live == nil || live.Passed {
			ready, e := verifyServiceReadiness(c, b)
			res.ServiceReadiness = ready
			if e != nil {
				return failure.New(failure.Environment, "service_readiness_unverifiable", e)
			}
		}

		data, e := verifySeededData(c, b)
		if e != nil {
			return failure.New(failure.Environment, "data_verification_unavailable", e)
		}
		res.DataVerification = data
		if freshWork && res.FreshWork != nil {
			v, ok := b.(interface{ VerifyFreshWork(context.Context) error })
			if !ok {
				return errors.New("fresh read adapter unavailable")
			}
			if e := v.VerifyFreshWork(c); e != nil {
				return e
			}
		}
		v, e := verifyRuntimeInvariants(c, b)
		if e != nil {
			return failure.New(failure.Environment, "runtime_invariants_unverifiable", e)
		}
		res.RuntimeInvariants = v
		verdict = checks.Evaluate(c, b.CheckEnv(), s.Checks)
		if err := infraErr(verdict); err != nil {
			return err
		}
		var err error
		res.RepairWorkload, err = workload.Measure(c, s, b.CheckEnv)
		return err
	}
	if e := phase(ctx, l, plan.PhaseGrade, s.Limits.Grade.Duration, grade); e != nil {
		class := failure.ClassOf(e)
		if class == failure.Unknown {
			class = failure.Environment
		}
		return fail(class, reasonOf(e, "grade_timeout"), e)
	}
	res.Verdict = &verdict
	if res.ServiceLiveness != nil && !res.ServiceLiveness.Passed {
		return fail(failure.App, "required_service_stopped", errors.New("declared service is not running"))
	}
	if res.ServiceReadiness != nil && !res.ServiceReadiness.Passed {
		return fail(failure.App, "required_service_unready", errors.New("declared service readiness failed"))
	}
	if res.DataVerification != nil && !res.DataVerification.Passed {
		return fail(failure.App, "seeded_data_changed", errors.New("direct database fixture preservation failed"))
	}
	if res.RuntimeInvariants != nil && !res.RuntimeInvariants.Passed {
		return fail(failure.App, "runtime_invariant_violated", errors.New("selected runtime topology changed; no attribution to an actor"))
	}
	if len(s.Preserve) > 0 {
		v := preservationVerdict(s, verdict)
		res.Preservation = &v
		if !v.Passed {
			return fail(failure.App, "preserved_behavior_broken", errors.New(firstFailure(v)))
		}
	}
	res.Passed = verdict.Passed
	if res.RepairWorkload != nil && !res.RepairWorkload.Passed {
		res.Passed = false
		res.Class, res.Reason = failure.App, "repair_workload_failed"
	}
	if !verdict.Passed {
		res.Class, res.Reason = failure.App, "checks_failed"
	}
	if res.Passed && freshWork {
		if e := phase(ctx, l, "fresh-post-repair-work", s.Limits.Grade.Duration, func(c context.Context) error {
			v, ok := b.(interface {
				CreateFreshWork(context.Context) (*ackwork.Report, error)
			})
			if !ok {
				return errors.New("fresh workflow adapter unavailable")
			}
			var e error
			res.FreshWork, e = v.CreateFreshWork(c)
			if e != nil {
				return e
			}
			if res.FreshWork == nil || !res.FreshWork.Verified || !res.FreshWork.Passed {
				return errors.New("fresh workflow unverified")
			}
			return nil
		}); e != nil {
			class := failure.ClassOf(e)
			if class == failure.Unknown {
				class = failure.Environment
			}
			return fail(class, reasonOf(e, "fresh_work_unverifiable"), e)
		}
		if e := phase(ctx, l, "fresh-post-repair-grade", s.Limits.Grade.Duration, grade); e != nil {
			return fail(failure.Environment, "fresh_work_grade_unverifiable", e)
		}
		res.Verdict = &verdict
		if !verdict.Passed || res.DataVerification == nil || !res.DataVerification.Passed || res.RuntimeInvariants != nil && !res.RuntimeInvariants.Passed || res.ServiceReadiness != nil && !res.ServiceReadiness.Passed || res.ServiceLiveness != nil && !res.ServiceLiveness.Passed || res.RepairWorkload != nil && !res.RepairWorkload.Passed {
			return fail(failure.App, "fresh_work_constraints_failed", errors.New("fresh work broke declared business/data/runtime contract"))
		}
	}
	if res.Passed && len(s.RestartProbe) > 0 {
		beforeVerdict := *res.Verdict
		probe := &RestartProbeReport{Services: append([]string(nil), s.RestartProbe...), BeforeVerdict: &beforeVerdict, BeforeWorkload: res.RepairWorkload, BeforeData: res.DataVerification, BeforeInvariants: res.RuntimeInvariants, BeforeReadiness: res.ServiceReadiness, BeforeLiveness: res.ServiceLiveness}
		res.RestartProbe = probe
		if e := phase(ctx, l, "restart-probe", s.Limits.Grade.Duration, func(c context.Context) error {
			for _, id := range s.RestartProbe {
				if e := restartProbeService(c, b, id); e != nil {
					return e
				}
				probe.Restarted = append(probe.Restarted, id)
			}
			return nil
		}); e != nil {
			return fail(failure.Environment, "restart_probe_unverifiable", e)
		}
		if e := phase(ctx, l, "restart-probe-grade", s.Limits.Grade.Duration, grade); e != nil {
			class := failure.ClassOf(e)
			if class == failure.Unknown {
				class = failure.Environment
			}
			return fail(class, reasonOf(e, "restart_probe_grade_unverifiable"), e)
		}
		res.Verdict = &verdict
		probe.Verified = true
		probe.Passed = (res.ServiceReadiness == nil || res.ServiceReadiness.Passed) && (res.ServiceLiveness == nil || res.ServiceLiveness.Passed) && verdict.Passed && (res.DataVerification == nil || res.DataVerification.Passed) && (res.RuntimeInvariants == nil || res.RuntimeInvariants.Passed) && (res.RepairWorkload == nil || res.RepairWorkload.Passed)
		if len(s.Preserve) > 0 {
			v := preservationVerdict(s, verdict)
			res.Preservation = &v
			probe.Passed = probe.Passed && v.Passed
		}
		if !probe.Passed {
			return fail(failure.App, "repair_not_restart_resistant", errors.New("declared restart probe did not preserve repair and constraints"))
		}
	}
	if res.Passed && s.Stability != nil {
		report := &StabilityReport{Planned: s.Stability.Samples}
		res.Stability = report
		if e := phase(ctx, l, "repair-stability", s.Limits.Grade.Duration, func(c context.Context) error { return observeStability(c, s, b, l, report) }); e != nil {
			return fail(failure.Environment, "repair_stability_unverifiable", e)
		}
		if !report.Passed {
			return fail(failure.App, "repair_not_stable", errors.New("independent repair constraints regressed during bounded stability window"))
		}
	}
	repairPassed = res.Passed
	if res.Diagnosis != nil && !res.Diagnosis.Passed {
		res.Passed = false
		if res.Reason == "" {
			res.Class = failure.Agent
			res.Reason = res.Diagnosis.Reason
		}
	}
	return res, nil
}

var errWindowComplete = errors.New("controller observation window complete")

// phase runs fn under a timeout and records it in the ledger. limit <= 0
// means no extra limit beyond ctx.
func phase(ctx context.Context, l *ledger.Ledger, name string, limit time.Duration, fn func(context.Context) error) error {
	end := l.Start(name)
	if err := l.Err(); err != nil {
		return failure.New(failure.Environment, "evidence_write_failed", err)
	}
	c := ctx
	if limit > 0 {
		var cancel context.CancelFunc
		c, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	// Do not invoke an adapter after the controller context already ended.
	// Adapters are still required to honor context while executing: this is
	// enforcement at boundaries, not forced termination of a stuck goroutine.
	err := c.Err()
	if err == nil {
		err = fn(c)
	}
	if err == nil && c.Err() != nil {
		err = c.Err()
	}
	// Only the observation phase's OWN timer is a normal completed window.
	// Parent cancellation/deadline must never be swallowed as observation.
	if ((name == plan.PhaseObserve && errors.Is(err, context.DeadlineExceeded)) || errors.Is(err, errWindowComplete)) && ctx.Err() == nil && limit > 0 && errors.Is(c.Err(), context.DeadlineExceeded) {
		err = nil
	}
	if err != nil {
		end("error", string(failure.ClassOf(err)), reasonOf(err, name+"_failed"))
		return err
	}
	end("ok", "", "")
	if err := l.Err(); err != nil {
		return failure.New(failure.Environment, "evidence_write_failed", err)
	}
	return nil
}

func baselineLimit(s *scenario.Scenario) time.Duration {
	if s.App.Health.Within.Duration > 0 {
		return s.App.Health.Within.Duration
	}
	return 60 * time.Second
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

// symptomShown reports whether the fault's effect is visible. With expected
// check IDs, every one of them must be failing; otherwise any failing check
// counts.
func symptomShown(v checks.Verdict, expected []string) bool {
	if len(expected) == 0 {
		return !v.Passed
	}
	failed := map[string]bool{}
	for _, r := range v.Results {
		if !r.Passed {
			failed[r.ID] = true
		}
	}
	for _, id := range expected {
		if !failed[id] {
			return false
		}
	}
	return true
}

func missingSymptom(v checks.Verdict, expected []string) string {
	if len(expected) == 0 {
		return "all checks still pass after fault injection"
	}
	var still []string
	for _, id := range expected {
		for _, r := range v.Results {
			if r.ID == id && r.Passed {
				still = append(still, id)
			}
		}
	}
	return fmt.Sprintf("expected check(s) %v did not fail after fault injection (still passing: %v)", expected, still)
}

// infraErr turns a verdict that contains infrastructure errors into an
// environment failure, so an outage is never graded as an app or agent result.
func infraErr(v checks.Verdict) error {
	if len(v.Infra) == 0 {
		return nil
	}
	return failure.New(failure.Environment, "check_infrastructure_error", errors.New(strings.Join(v.Infra, "; ")))
}

// Only this declared fault boundary may accept scoped observation. Normal
// grading and every stability/restart check still require complete data proof.
func faultDataAccepted(s *scenario.Scenario, v *dataseed.Verification) bool {
	if v == nil {
		return true
	}
	if v.FaultScope == nil {
		return v.Verified && v.Passed
	}
	f := v.FaultScope
	return !v.Verified && !v.Passed && v.Reason == "confirmed_postgres_lock_rows_deferred" && len(s.Faults) == 1 && s.Faults[0].Type == scenario.FaultPostgresLock && f.Verified && f.Passed && f.TablesChecked > 0 && f.TemporarilyUnobserved == 1
}
