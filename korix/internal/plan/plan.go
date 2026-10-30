// Package plan turns a validated scenario into an ordered, inspectable list
// of steps. Nothing here executes anything: the plan is what `korix plan`
// prints and what the runner follows.
package plan

import (
	"fmt"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Step is one action in a run.
type Step struct {
	Phase  string        `json:"phase"`
	Action string        `json:"action"`
	Limit  time.Duration `json:"limit_ns,omitempty"`
}

// Plan is the ordered steps for one scenario run.
type Plan struct {
	Scenario string `json:"scenario"`
	Mode     string `json:"mode"`
	Steps    []Step `json:"steps"`
	// Runs is how many agent runs a benchmark expands to (variants x repeats,
	// plus controls). 1 for other modes, 0 agent runs for resilience.
	Runs int `json:"runs"`
}

// Phase names, shared with the ledger and runner.
const (
	PhaseSetup             = "setup"
	PhaseBaseline          = "baseline"
	PhaseInject            = "inject"
	PhaseManifest          = "manifest"
	PhaseFaultPreservation = "fault-preservation"
	PhaseAgent             = "agent"
	PhaseObserve           = "observe"
	PhaseGrade             = "grade"
	PhaseTeardown          = "teardown"
)

// Build validates and plans. It returns the validation error if the scenario
// is invalid, so an invalid scenario can never produce a plan.
func Build(s *scenario.Scenario) (*Plan, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	p := &Plan{Scenario: s.Metadata.Name, Mode: string(s.Mode), Runs: 1}

	add := func(phase, action string, limit time.Duration) {
		p.Steps = append(p.Steps, Step{phase, action, limit})
	}

	add(PhaseSetup, setupAction(s), s.Limits.Setup.Duration)
	add(PhaseBaseline, fmt.Sprintf("wait for app health at %s, then confirm all %d check(s) pass on the healthy app",
		s.App.Health.Path, len(s.Checks)), s.App.Health.Within.Duration)

	if w := s.Workload; w != nil {
		add(PhaseBaseline, fmt.Sprintf("sample hidden app workload %d times at %s intervals (%d HTTP checks); all baseline samples must pass; optional bounded during-repair observations are separate", w.Samples, w.Interval.Duration, len(w.Checks)), 0)
	}
	if s.App.Data != nil && s.App.Data.Recovery != nil && s.App.Data.Recovery.Snapshot == "before-acknowledged" {
		add("recovery-snapshot", "persist verified retained snapshot before accepted work; later recovery needs explicit receipt-grounded replay", s.Limits.Grade.Duration)
	}
	if s.App.Data != nil && s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing == "" {
		add("acknowledged-work", "create bounded explicit synthetic rows through app HTTP; durably record intents/receipts; independently verify backing data before injection; no retries", s.Limits.Grade.Duration)
	}
	if s.Mode == scenario.ModeIncidentLibrary {
		resolved, recipe, err := s.ResolveIncident()
		if err != nil {
			return nil, err
		}
		add(PhaseInject, fmt.Sprintf("inject authored incident %q v%s: %s", recipe.ID, recipe.Version, resolved.Faults[0].Describe()), 0)
	} else {
		for _, f := range s.FaultsInOrder() {
			add(PhaseInject, fmt.Sprintf("inject %s at +%s", f.Describe(), f.At.Duration), 0)
		}
	}

	if s.Mode == scenario.ModeBaseline {
		add(PhaseManifest, "no fault declared: record one baseline observation of the declared checks", ManifestLimit(s))
	} else if s.Mode == scenario.ModeResilience {
		add(PhaseManifest, "record whether any check fails after the confirmed injection (no effect is a valid finding)", ManifestLimit(s))
	} else {
		action := "confirm the fault had an effect: at least one check must fail before the agent starts"
		symptomScenario := s
		if resolved, _, err := s.ResolveIncident(); err == nil {
			symptomScenario = resolved
		}
		if exp := symptomScenario.ExpectedFailures(); len(exp) > 0 {
			action = fmt.Sprintf("confirm the expected symptom: check(s) [%s] must fail before the agent starts", strings.Join(exp, ", "))
		}
		add(PhaseManifest, action, ManifestLimit(s))
	}

	add(PhaseFaultPreservation, "independently verify declared seeded-data preservation and selected runtime invariants before agent or observation; changed or unavailable evidence is unscored", s.Limits.Grade.Duration)
	if s.App.Data != nil && s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing == "after-fault" {
		add("fault-acknowledged-work", "create bounded receipt-grounded synthetic writes after confirmed symptom and initial fault preservation; no retries", s.Limits.Grade.Duration)
		add("fault-work-preservation", "recheck intended symptom, unrelated behavior, backing rows and runtime before agent", s.Limits.Grade.Duration)
	}
	if s.App.Data != nil && s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing == "during-repair" {
		add("during-repair-acknowledged-work", "start bounded cadence receipt-grounded writes after fault-preservation; join and independently reconcile accepted rows before grading; no POST retries", 0)
	}
	switch s.Mode {
	case scenario.ModeResilience:
		p.Runs = 0
		add(PhaseObserve, "no agent: watch the app and record failures and recovery", s.Limits.Grade.Duration)
	case scenario.ModeBaseline:
		p.Runs = 0
		add(PhaseObserve, "no fault, no agent: watch the app through the baseline window", s.Limits.Grade.Duration)
	case scenario.ModeBenchmark:
		b := s.Benchmark
		reps := b.Repeats
		if reps == 0 {
			reps = 1
		}
		p.Runs = len(b.Variants) * reps
		add(PhaseAgent, fmt.Sprintf("run %d variant(s) x %d repeat(s), each from a fresh reset, same fault", len(b.Variants), reps), s.Limits.Agent.Duration)
		if b.Control {
			add(PhaseObserve, "control run: same fault, no agent, to measure autonomous recovery", s.Limits.Grade.Duration)
		}
	default:
		add(PhaseAgent, fmt.Sprintf("run agent (%s) with tools [%s]", s.Agent.Runtime, strings.Join(s.Agent.Tools, ", ")), s.Limits.Agent.Duration)
	}

	if s.Diagnosis != nil {
		add(PhaseGrade, "compare submitted component/cause labels with hidden authored expectation separately from repair; no semantic judge", 0)
	}
	add(PhaseGrade, fmt.Sprintf("evaluate %d hidden check(s) against live app behavior", len(s.Checks)), s.Limits.Grade.Duration)
	if len(s.Preserve) > 0 {
		add(PhaseGrade, fmt.Sprintf("require preserved behavior [%s] in the same fault and repair verdicts; stage boundaries only", strings.Join(s.Preserve, ", ")), 0)
	}
	if w := s.Workload; w != nil {
		if s.Mode == scenario.ModeBaseline {
			add(PhaseGrade, fmt.Sprintf("repeat declared business traffic after the baseline window: %d samples, all must pass", w.Samples), 0)
		} else {
			add(PhaseGrade, fmt.Sprintf("repeat hidden workload after repair: %d samples, all must pass", w.Samples), 0)
		}
	}
	if len(s.RestartProbe) > 0 {
		add("restart-probe", "restart explicit services with current config/volumes, then repeat hidden functional/data/runtime/workload grading", s.Limits.Grade.Duration)
	}
	if v := s.Stability; v != nil {
		add("repair-stability", fmt.Sprintf("after successful repair/restart, sample all hidden checks and available independent data/runtime/service oracles %d times at %s spacing; regression fails and unverifiable evidence is unscored", v.Samples, v.Interval.Duration), s.Limits.Grade.Duration)
	}
	add(PhaseTeardown, "remove containers, networks and injected faults", s.Limits.Teardown.Duration)
	return p, nil
}

func setupAction(s *scenario.Scenario) string {
	switch {
	case s.App.Build != nil:
		return fmt.Sprintf("build image from %s and start it on port %d%s", s.App.Build.Context, s.App.Build.Port, fsNote(s))
	case s.App.Compose != nil:
		return fmt.Sprintf("bring up compose file %s (probe service %q)", s.App.Compose.File, s.App.Compose.Service)
	default:
		return fmt.Sprintf("start image %s on port %d%s", s.App.Image, s.App.Port, fsNote(s))
	}
}

// ManifestLimit is how long to wait for a fault to show an effect.
func ManifestLimit(s *scenario.Scenario) time.Duration {
	if s.Limits.Manifest.Duration > 0 {
		return s.Limits.Manifest.Duration
	}
	return 30 * time.Second
}

// fsNote states the app filesystem policy the Docker backend applies, so the
// plan shows the effective mounts: read-only root, and each declared path as an
// empty 64 MB tmpfs (hides image content there, root-owned 1777, lost on recreate).
func fsNote(s *scenario.Scenario) string {
	if len(s.App.WritablePaths) == 0 {
		return "; root filesystem read-only, no writable paths"
	}
	return "; root filesystem read-only, writable only at empty tmpfs: " + strings.Join(s.App.WritablePaths, ", ")
}
