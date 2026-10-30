package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strings"

	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
)

func inspectExperimentCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("inspect-experiment", flag.ContinueOnError)
	fs.SetOutput(errw)
	dir := fs.String("out", "", "existing experiment output directory")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *dir == "" || fs.NArg() != 0 {
		fmt.Fprintln(errw, "usage: korix inspect-experiment --out DIR (recorded evidence only)")
		return 2
	}
	st, err := os.Lstat(*dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(errw, "real experiment directory required")
		return 3
	}
	root, err := os.OpenRoot(*dir)
	if err != nil {
		return 3
	}
	defer root.Close()
	read := func(name string, target any) error {
		parts := strings.Split(name, "/")
		if len(parts) > 1 {
			st, e := root.Lstat(parts[0])
			if e != nil {
				return e
			}
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return errors.New("real attempt directory required")
			}
		}
		st, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 || st.Size() > 4<<20 {
			return errors.New("bounded regular evidence required")
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
		if err != nil {
			return err
		}
		if len(raw) > 4<<20 {
			return errors.New("bounded evidence required")
		}
		if err = validateEvidenceJSON(raw); err != nil {
			return err
		}
		if err = json.Unmarshal(raw, target); err != nil {
			return err
		}
		return nil
	}
	var report experiment.LoopReport
	if err = read("experiment.json", &report); err != nil {
		fmt.Fprintln(errw, "experiment report unavailable or invalid")
		return 3
	}
	validStop := map[string]bool{"verified_repair": true, "attempt_limit": true, "cancelled": true, "attempt_already_consumed": true, "budget_stop": true, "reset_unverified": true, "agent_execution_error": true, "evaluation_unverified": true, "evidence_unavailable": true}
	if !validStop[report.Stop] {
		fmt.Fprintln(errw, "missing or unsupported experiment stop state")
		return 3
	}
	if len(report.Attempts) > 100 {
		fmt.Fprintln(errw, "too many attempts")
		return 3
	}
	type attemptView struct {
		Grade        recordedGrade       `json:"independent_grade"`
		ID           string              `json:"id"`
		Passed       bool                `json:"passed"`
		Scored       bool                `json:"scored"`
		RepairPassed *bool               `json:"repair_passed,omitempty"`
		CleanupError bool                `json:"cleanup_error"`
		Class        string              `json:"class"`
		Reason       string              `json:"reason"`
		ModelUsage   *llmbroker.Usage    `json:"model_usage"`
		Diagnosis    *diagnosis.Verdict  `json:"diagnosis,omitempty"`
		Phases       *gateway.PhaseUsage `json:"phases,omitempty"`
	}
	views := []attemptView{}
	seen := map[string]bool{}
	missing := []string{}
	missingUsage := []string{}
	terminalGrade := report.Stop == "verified_repair" || report.Stop == "attempt_limit"
	allUsage := len(report.Attempts) > 0 && terminalGrade
	totalCalls := 0
	totalUSD := 0.0
	var totalTokens int64
	allTokens := len(report.Attempts) > 0 && terminalGrade
	for index, a := range report.Attempts {
		if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}-a[0-9]{3}$`).MatchString(a.AttemptID) || seen[a.AttemptID] {
			fmt.Fprintln(errw, "invalid or repeated attempt identity")
			return 3
		}
		if index > 0 && (!strings.HasPrefix(a.AttemptID, strings.TrimSuffix(report.Attempts[0].AttemptID, "-a001")+"-a") || a.AttemptID != fmt.Sprintf("%s-a%03d", strings.TrimSuffix(report.Attempts[0].AttemptID, "-a001"), index+1)) {
			fmt.Fprintln(errw, "attempt sequence inconsistent")
			return 3
		}
		if index == 0 && !strings.HasSuffix(a.AttemptID, "-a001") {
			fmt.Fprintln(errw, "first attempt identity inconsistent")
			return 3
		}
		if a.Passed && (!report.Passed || index != len(report.Attempts)-1) {
			fmt.Fprintln(errw, "successful attempt followed by retry")
			return 3
		}
		seen[a.AttemptID] = true
		var r runner.Result
		var evidence json.RawMessage
		if err = read(a.AttemptID+"/result.json", &evidence); err != nil {
			if os.IsNotExist(err) {
				missing = append(missing, a.AttemptID+"/result.json")
				continue
			}
			fmt.Fprintln(errw, "attempt evidence invalid or unsafe")
			return 3
		}
		if err = json.Unmarshal(evidence, &r); err != nil {
			fmt.Fprintln(errw, "invalid attempt result")
			return 3
		}
		if a.Passed != r.Passed || !a.Verified || !r.Scored || r.CleanupError != "" {
			fmt.Fprintln(errw, "attempt verdict/cleanup evidence inconsistent")
			return 3
		}
		var usage *llmbroker.Usage
		var recorded llmbroker.Usage
		usagePath := a.AttemptID + "/model-usage.json"
		if err = read(usagePath, &recorded); err != nil {
			if !os.IsNotExist(err) {
				fmt.Fprintln(errw, "invalid model usage evidence")
				return 3
			}
			missingUsage = append(missingUsage, usagePath)
			allUsage = false
			allTokens = false
		} else {
			if recorded.Calls < 0 || recorded.Calls > 200 || recorded.ReportedUSD < 0 || math.IsNaN(recorded.ReportedUSD) || math.IsInf(recorded.ReportedUSD, 0) || recorded.TokenMeasuredCalls < 0 || recorded.TokenMeasuredCalls > recorded.Calls {
				fmt.Fprintln(errw, "model usage counters invalid")
				return 3
			}
			if recorded.TokensComplete && recorded.TokenMeasuredCalls != recorded.Calls {
				fmt.Fprintln(errw, "token completeness inconsistent")
				return 3
			}
			for _, value := range []*int64{recorded.InputTokens, recorded.OutputTokens, recorded.TotalTokens} {
				if value != nil && (*value < 0 || *value > 1000000000) {
					fmt.Fprintln(errw, "token usage invalid")
					return 3
				}
			}
			if recorded.TokenMeasuredCalls > 0 {
				if recorded.InputTokens == nil || recorded.OutputTokens == nil || recorded.TotalTokens == nil || *recorded.TotalTokens != *recorded.InputTokens+*recorded.OutputTokens {
					fmt.Fprintln(errw, "token totals inconsistent")
					return 3
				}
			} else if recorded.InputTokens != nil || recorded.OutputTokens != nil || recorded.TotalTokens != nil {
				fmt.Fprintln(errw, "tokens without measured calls")
				return 3
			}
			usage = &recorded
			totalCalls += recorded.Calls
			totalUSD += recorded.ReportedUSD
			if !recorded.CostComplete {
				allUsage = false
			}
			if recorded.TokensComplete && recorded.TotalTokens != nil {
				totalTokens += *recorded.TotalTokens
			} else {
				allTokens = false
			}
		}
		var phase *gateway.PhaseUsage
		var observed gateway.PhaseUsage
		if err = read(a.AttemptID+"/agent-phase-usage.json", &observed); err == nil {
			validCurrent := map[string]bool{"not_started": true, "diagnosis": true, "repair": true, "submitted": true}
			if !validCurrent[observed.Current] {
				fmt.Fprintln(errw, "phase state invalid")
				return 3
			}
			for _, counter := range []gateway.PhaseCounters{observed.Diagnosis, observed.Repair} {
				if counter.Calls < 0 || counter.ModelCalls < 0 || counter.ModelCalls > counter.Calls || counter.MaxCalls < 0 || counter.MaxCalls > 1000 || counter.MaxModelCalls < 0 || counter.MaxModelCalls > 200 || counter.TimeoutSeconds < 0 || counter.TimeoutSeconds > 3600 {
					fmt.Fprintln(errw, "phase counters invalid")
					return 3
				}
			}
			phase = &observed
		} else if !os.IsNotExist(err) {
			fmt.Fprintln(errw, "phase evidence invalid")
			return 3
		}
		grade, gradeErr := projectRecordedGrade(r, evidence)
		if gradeErr != nil {
			fmt.Fprintln(errw, "independent grade summary invalid")
			return 3
		}
		views = append(views, attemptView{Grade: grade, ID: a.AttemptID, Passed: r.Passed, Scored: r.Scored, RepairPassed: r.RepairPassed, CleanupError: r.CleanupError != "", Class: string(r.Class), Reason: r.Reason, ModelUsage: usage, Diagnosis: r.Diagnosis, Phases: phase})
	}
	if report.Passed && (report.Stop != "verified_repair" || len(report.Attempts) == 0 || !report.Attempts[len(report.Attempts)-1].Passed) {
		fmt.Fprintln(errw, "experiment success inconsistent")
		return 3
	}
	var aggregateUSD *float64
	var aggregateCalls *int
	var aggregateTokens *int64
	if allUsage && len(missing) == 0 {
		aggregateUSD = &totalUSD
		aggregateCalls = &totalCalls
	}
	if allTokens && len(missing) == 0 {
		aggregateTokens = &totalTokens
	}
	response := map[string]any{"aggregate_provider_reported_usd": aggregateUSD, "aggregate_model_calls": aggregateCalls, "aggregate_tokens": aggregateTokens, "missing_model_usage": missingUsage, "api_version": "korix/experiment-inspection-v1alpha1", "recorded_passed": report.Passed, "stop": report.Stop, "attempts": views, "missing_artifacts": missing, "complete_recorded_evidence": len(missing) == 0 && terminalGrade, "caveat": "Recorded local evidence only, not a fresh runtime, billing, reset or model-quality verification. Private prompts, trajectory, app configuration and diagnosis labels omitted."}
	// No private artifact paths outside the caller-selected root are opened.
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(response); err != nil {
		return 3
	}
	return 0
}
