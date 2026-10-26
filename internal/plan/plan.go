// Package plan turns a validated scenario into an ordered, inspectable list
// of steps. Nothing here executes anything: the plan is what `korix plan`
// prints and what the runner follows.
package plan

import (
	"fmt"
	"sort"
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
	PhaseSetup    = "setup"
	PhaseBaseline = "baseline"
	PhaseInject   = "inject"
	PhaseManifest = "manifest"
	PhaseAgent    = "agent"
	PhaseObserve  = "observe"
	PhaseGrade    = "grade"
	PhaseTeardown = "teardown"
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

	if s.Mode == scenario.ModeIncidentLibrary {
		add(PhaseInject, fmt.Sprintf("inject incident %q from the library", s.Incident.ID), 0)
	} else {
		faults := append([]scenario.Fault(nil), s.Faults...)
		sort.SliceStable(faults, func(i, j int) bool { return faults[i].At.Duration < faults[j].At.Duration })
		for _, f := range faults {
			add(PhaseInject, fmt.Sprintf("inject %s on %s (id %s) at +%s", f.Type, f.Target, f.ID, f.At.Duration), 0)
		}
	}

	if s.Mode != scenario.ModeResilience {
		add(PhaseManifest, "confirm the fault had an effect: at least one check must fail before the agent starts", ManifestLimit(s))
	}

	switch s.Mode {
	case scenario.ModeResilience:
		p.Runs = 0
		add(PhaseObserve, "no agent: watch the app and record failures and recovery", s.Limits.Grade.Duration)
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
		add(PhaseAgent, fmt.Sprintf("run agent (%s) with tools [%s]", s.Agent.Runtime, join(s.Agent.Tools)), s.Limits.Agent.Duration)
	}

	add(PhaseGrade, fmt.Sprintf("evaluate %d hidden check(s) against live app behavior", len(s.Checks)), s.Limits.Grade.Duration)
	add(PhaseTeardown, "remove containers, networks and injected faults", s.Limits.Teardown.Duration)
	return p, nil
}

func setupAction(s *scenario.Scenario) string {
	switch {
	case s.App.Build != nil:
		return fmt.Sprintf("build image from %s and start it on port %d", s.App.Build.Context, s.App.Build.Port)
	case s.App.Compose != nil:
		return fmt.Sprintf("bring up compose file %s (probe service %q)", s.App.Compose.File, s.App.Compose.Service)
	default:
		return fmt.Sprintf("start image %s on port %d", s.App.Image, s.App.Port)
	}
}

func join(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// ManifestLimit is how long to wait for a fault to show an effect.
func ManifestLimit(s *scenario.Scenario) time.Duration {
	if s.Limits.Manifest.Duration > 0 {
		return s.Limits.Manifest.Duration
	}
	return 30 * time.Second
}
