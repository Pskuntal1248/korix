package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/plan"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// AttemptResources must be freshly constructed for each attempt. Backend Setup
// creates a fresh baseline and Teardown must remove it before any next attempt.
// Factory attaches model brokers and gateway actions to the supplied same budget.
// Evidence is attempt-private and must be closed even when Run fails.
type AttemptResources struct {
	// FreshIdentity must match the controller-selected attempt ID. Factories
	// must use it for all runtime resource and artifact namespaces.
	FreshIdentity string
	Backend       Backend
	Agent         Agent
	Evidence      *ledger.Ledger
	Close         io.Closer
	// VerifyReset must independently verify the complete controller reset contract
	// after Setup and before baseline/fault/agent effects. Image-only checks are
	// insufficient. It must never use an agent-supplied reset assertion.
	VerifyReset func(context.Context, Backend) error
}
type AttemptFactory func(context.Context, string, experiment.Feedback, *experiment.Ledger) (AttemptResources, error)
type ExperimentAttempt struct {
	ID     string  `json:"id"`
	Result *Result `json:"result"`
}
type ExperimentReport struct {
	Attempts []ExperimentAttempt `json:"attempts"`
	Passed   bool                `json:"passed"`
	Stop     string              `json:"stop"`
}

// RunExperiment repeats the existing complete lifecycle, never an agent's own
// claimed reset or verdict. Every retry receives a new backend, agent and phase
// state. Baseline, independent injection confirmation, symptom manifestation,
// grading, preservation and cleanup all run again. Only a scored application
// failure permits retry; environment/agent/evidence/budget uncertainty stops.
// Record must durably save each controller result before another attempt.
func RunExperiment(ctx context.Context, s *scenario.Scenario, identity string, maxAttempts int, budget *experiment.Ledger, factory AttemptFactory, record func(ExperimentAttempt) error) (ExperimentReport, error) {
	var report ExperimentReport
	if s == nil || s.Mode.WithoutAgent() || factory == nil || record == nil {
		return report, errors.New("repair experiment requires an agent scenario and complete controller factory/evidence")
	}
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}$`).MatchString(identity) || maxAttempts < 1 || maxAttempts > 100 || budget == nil {
		return report, errors.New("repair experiment requires bounded identity, attempts and shared budget")
	}
	// Freeze the complete private scenario once. Each attempt receives a fresh
	// copy, so a backend/caller mutation cannot silently change the fault/checks
	// or carry private candidate state into the next attempt. JSON is unsuitable
	// because hidden diagnosis expectations are deliberately omitted there.
	if err := s.Validate(); err != nil {
		return report, err
	}
	frozen, err := yaml.Marshal(s)
	if err != nil {
		return report, err
	}
	feedback := experiment.FeedbackNone
	for n := 1; n <= maxAttempts; n++ {
		if e := ctx.Err(); e != nil {
			report.Stop = "cancelled"
			return report, e
		}
		if e := budget.Step(); e != nil {
			report.Stop = "budget_stop"
			return report, e
		}
		var attemptScenario scenario.Scenario
		if err := yaml.Unmarshal(frozen, &attemptScenario); err != nil {
			return report, err
		}
		id := fmt.Sprintf("%s-a%03d", identity, n)
		if err := budget.BeginAttempt(id); err != nil {
			report.Stop = "attempt_already_consumed"
			return report, err
		}
		remaining := budget.Remaining()
		attemptCtx, cancel := context.WithTimeout(ctx, time.Duration(remaining.MaxSeconds)*time.Second)
		resources, e := factory(attemptCtx, id, feedback, budget)
		if e != nil {
			cancel()
			if resources.Close != nil {
				_ = resources.Close.Close()
			}
			report.Stop = "factory_failed"
			return report, e
		}
		if resources.FreshIdentity != id || resources.Backend == nil || resources.Agent == nil || resources.Evidence == nil || resources.Close == nil || resources.VerifyReset == nil {
			cancel()
			if resources.Close != nil {
				_ = resources.Close.Close()
			}
			report.Stop = "factory_failed"
			return report, errors.New("incomplete attempt resources")
		}
		// Check elapsed budget after construction as well. Close resources before
		// returning if construction consumed the remaining allowance.
		if e = budget.Step(); e != nil {
			cancel()
			_ = resources.Close.Close()
			report.Stop = "budget_stop"
			return report, e
		}
		resources.Evidence.Observe(func(r ledger.Record) error {
			// Cleanup must remain available even after spending closes. All other
			// controller phase boundaries consume the aggregate step/time allowance.
			if r.Event == "start" && r.Phase != "teardown" {
				if err := budget.Step(); err != nil {
					return err
				}
				if r.Phase == plan.PhaseBaseline {
					return resources.VerifyReset(attemptCtx, resources.Backend)
				}
				return nil
			}
			return nil
		})
		current, runErr := Run(attemptCtx, &attemptScenario, resources.Backend, resources.Agent, resources.Evidence)
		cancel()
		closeErr := resources.Close.Close()
		attempt := ExperimentAttempt{ID: id, Result: current}
		if e = record(attempt); e != nil {
			report.Stop = "evidence_unavailable"
			return report, e
		}
		report.Attempts = append(report.Attempts, attempt)
		if closeErr != nil {
			report.Stop = "evidence_unavailable"
			return report, closeErr
		}
		if current == nil || !current.Scored || current.CleanupError != "" {
			report.Stop = "lifecycle_unverified"
			return report, errors.Join(errors.New("attempt lifecycle unverified"), runErr)
		}
		if runErr != nil && failure.ClassOf(runErr) != failure.App {
			report.Stop = "agent_execution_error"
			return report, runErr
		}
		if e = budget.Step(); e != nil {
			report.Stop = "budget_stop"
			return report, e
		}
		if current.Baseline == nil || !current.Baseline.Passed || current.FaultManifested == nil || !*current.FaultManifested || len(current.Injections) == 0 {
			report.Stop = "reset_unverified"
			return report, errors.New("baseline or manifested fault unavailable")
		}
		for _, in := range current.Injections {
			if !in.Applied {
				report.Stop = "reset_unverified"
				return report, errors.New("injection unverified")
			}
		}
		if current.Passed {
			report.Passed = true
			report.Stop = "verified_repair"
			return report, nil
		}
		feedback = experiment.FeedbackRepairFailed
	}
	report.Stop = "attempt_limit"
	return report, nil
}
