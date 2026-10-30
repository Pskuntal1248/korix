package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// runRepairExperiment is explicit opt-in. It never turns a single paid-run
// approval into retries: the owned onboarding path continues to refuse nesting.
// The caller supplies one aggregate JSON allowance, whose original bounds and
// consumed effects persist independently of the chosen report/history path.
func runRepairExperiment(ctx context.Context, s *scenario.Scenario, project, policy, envFile, outDir, identity, budgetFile string, maxAttempts int, out, errw io.Writer) (returnCode int) {
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}$`).MatchString(identity) || budgetFile == "" || maxAttempts < 1 || maxAttempts > 100 || s.Mode.WithoutAgent() {
		fmt.Fprintln(errw, "repair experiment requires agent mode, stable lowercase identity, --experiment-budget FILE and 1..100 attempts")
		return 2
	}
	// Fresh resource names alone do not prove equal source/image baselines.
	// Only the explicit finite disposable-app contract is admitted.
	if err := statelessExperimentSupported(s); err != nil {
		fmt.Fprintln(errw, "repair experiment reset identity unsupported:", err)
		return 3
	}
	if _, err := admission.Compile(s, project, policy); err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	raw, e := os.ReadFile(budgetFile)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 2
	}
	var allowance experiment.Budget
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&allowance); e != nil {
		fmt.Fprintln(errw, e)
		return 2
	}
	if e = dec.Decode(new(any)); e != io.EOF {
		fmt.Fprintln(errw, "budget JSON must contain exactly one object")
		return 2
	}
	cfg, e := os.UserConfigDir()
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	budget, e := experiment.OpenPersistedLedger(identity, allowance, time.Now(), filepath.Join(cfg, "korix", "repair-experiments", identity+".json"))
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	defer budget.Close()
	if outDir == "" {
		outDir = filepath.Join("korix-results", identity)
	}
	if e = checkOutputIsolation(s, project, outDir); e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	if e = os.MkdirAll(filepath.Dir(outDir), 0700); e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	// Never reuse a prior experiment's artifacts or permit concurrent starts to
	// consume the same evidence namespace. No history is removed or overwritten.
	if e = os.Mkdir(outDir, 0700); e != nil {
		fmt.Fprintln(errw, "experiment output must be a new directory:", e)
		return 3
	}
	reset, prepErr := prepareStatelessExperiment(ctx, s, project, identity, budget)
	if prepErr != nil {
		fmt.Fprintln(errw, prepErr)
		return 3
	}
	defer func() {
		if err := reset.close(); err != nil {
			fmt.Fprintln(errw, "preparation cleanup unverified:", err)
			returnCode = 3
		}
	}()
	var current runner.Result
	var code int
	var attemptDir string
	report, e := experiment.RunLoop(ctx, identity, maxAttempts, budget, experiment.LoopHooks{
		Reset: func(c context.Context, id string) error {
			// Runtime reset happens in the full run lifecycle below, with fresh backend
			// and runtime IDs. Evaluate refuses any missing baseline/fault evidence.
			attemptDir = filepath.Join(outDir, id)
			if _, e := os.Lstat(attemptDir); !os.IsNotExist(e) {
				return errors.New("attempt output already exists or cannot be verified")
			}
			return nil
		},
		Agent: func(c context.Context, id string, feedback experiment.Feedback, shared *experiment.Ledger) error {
			// Clone owner scenario, add only closed-vocabulary failure feedback. Never
			// pass evaluator text, reference diagnosis, check names or stderr back.
			raw, e := yaml.Marshal(s)
			if e != nil {
				return e
			}
			var attempt scenario.Scenario
			if e = yaml.Unmarshal(raw, &attempt); e != nil {
				return e
			}
			if attempt.App.Build != nil {
				attempt.App.Port = attempt.App.Build.Port
				attempt.App.Build = nil
			}
			attempt.App.Image = reset.appImage
			if feedback != experiment.FeedbackNone {
				attempt.Agent.Task = s.Agent.AgentTask() + "\nPrevious attempt: " + string(feedback) + ". Start from the fresh baseline and diagnose independently."
			}
			remaining := shared.Remaining()
			c, cancel := context.WithTimeout(c, time.Duration(remaining.MaxSeconds)*time.Second)
			defer cancel()
			code = runPreparedScenarioReset(c, &attempt, project, policy, envFile, attemptDir, out, errw, id, func(r ledger.Record) error {
				if r.Event == "start" && r.Phase != "teardown" {
					return shared.Step()
				}
				return nil
			}, "", reset, shared)
			raw, e = os.ReadFile(filepath.Join(attemptDir, "result.json"))
			if e != nil {
				return e
			}
			current = runner.Result{} // Never retain omitted fields from the previous attempt.
			if e = json.Unmarshal(raw, &current); e != nil {
				return e
			}
			if code == 3 || !current.Scored || current.CleanupError != "" {
				return errors.New("attempt lifecycle or cleanup unverified")
			}
			diagnosisGradeFailure := current.Diagnosis != nil && current.Diagnosis.Verified && !current.Diagnosis.Passed && current.Reason == current.Diagnosis.Reason
			if (current.Class == failure.Agent && !diagnosisGradeFailure) || current.Class == failure.Unknown {
				return errors.New("agent execution failed; not a repair retry")
			}
			return nil
		},
		Evaluate: func(context.Context, string) (experiment.AttemptResult, error) {
			if current.Baseline == nil || !current.Baseline.Passed || current.FaultManifested == nil || !*current.FaultManifested || len(current.Injections) == 0 {
				return experiment.AttemptResult{}, errors.New("fresh baseline or manifested fault unverified")
			}
			for _, in := range current.Injections {
				if !in.Applied {
					return experiment.AttemptResult{}, errors.New("injection unverified")
				}
			}
			return experiment.AttemptResult{Verified: current.Scored, Passed: current.Passed}, nil
		},
		Record: func(a experiment.AttemptResult) error {
			raw, e := json.MarshalIndent(a, "", "  ")
			if e != nil {
				return e
			}
			return durableEvidence(filepath.Join(attemptDir, "attempt.json"), append(raw, '\n'))
		},
	})
	data, me := json.MarshalIndent(report, "", "  ")
	if me == nil {
		me = durableEvidence(filepath.Join(outDir, "experiment.json"), append(data, '\n'))
	}
	if e != nil || me != nil {
		fmt.Fprintln(errw, errors.Join(e, me))
		return 3
	}
	if report.Passed {
		return 0
	}
	return 1
}

// This predicate is capability admission, not evidence that a run was verified.
func repairExperimentResetVerified(s *scenario.Scenario) bool {
	return statelessExperimentSupported(s) == nil
}
