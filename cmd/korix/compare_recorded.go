package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Comparison here is a recorded side-by-side view, not common-source, runtime,
// model, benchmark or statistical comparability. It never starts an experiment.
func compareRecordedCmd(args []string, out, errw io.Writer) int {
	if len(args) < 2 || len(args) > 5 {
		fmt.Fprintln(errw, "usage: korix compare-recorded-experiments DIR DIR [DIR ...] (2..5 recorded experiments, no execution)")
		return 2
	}
	type row struct {
		Label          string            `json:"label"`
		RecordedPassed bool              `json:"recorded_passed"`
		Stop           string            `json:"stop"`
		Complete       bool              `json:"complete_recorded_evidence"`
		Attempts       int               `json:"attempts_recorded"`
		PassedAttempts int               `json:"passed_attempts_recorded"`
		Calls          *int              `json:"aggregate_model_calls"`
		Tokens         *int64            `json:"aggregate_tokens"`
		USD            *float64          `json:"aggregate_provider_reported_usd"`
		Grades         []json.RawMessage `json:"independent_grades"`
	}
	rows := []row{}
	seen := []os.FileInfo{}
	for i, dir := range args {
		st, e := os.Stat(dir)
		if e != nil {
			fmt.Fprintln(errw, "recorded directory unavailable")
			return 3
		}
		for _, prior := range seen {
			if os.SameFile(st, prior) {
				fmt.Fprintln(errw, "same recorded experiment supplied more than once")
				return 3
			}
		}
		seen = append(seen, st)
		var buffer, diagnostics bytes.Buffer
		if inspectExperimentCmd([]string{"--out", dir}, &buffer, &diagnostics) != 0 {
			fmt.Fprintf(errw, "recorded experiment %d unavailable/invalid; no partial comparison returned\n", i+1)
			return 3
		}
		var view struct {
			RecordedPassed bool     `json:"recorded_passed"`
			Stop           string   `json:"stop"`
			Complete       bool     `json:"complete_recorded_evidence"`
			Calls          *int     `json:"aggregate_model_calls"`
			Tokens         *int64   `json:"aggregate_tokens"`
			USD            *float64 `json:"aggregate_provider_reported_usd"`
			Attempts       []struct {
				Passed bool            `json:"passed"`
				Grade  json.RawMessage `json:"independent_grade"`
			} `json:"attempts"`
		}
		if e := json.Unmarshal(buffer.Bytes(), &view); e != nil {
			return 3
		}
		r := row{Label: fmt.Sprintf("experiment-%d", i+1), RecordedPassed: view.RecordedPassed, Stop: view.Stop, Complete: view.Complete, Attempts: len(view.Attempts), Calls: view.Calls, Tokens: view.Tokens, USD: view.USD, Grades: []json.RawMessage{}}
		for _, attempt := range view.Attempts {
			if attempt.Passed {
				r.PassedAttempts++
			}
			r.Grades = append(r.Grades, attempt.Grade)
		}
		rows = append(rows, r)
	}
	response := struct {
		APIVersion string   `json:"api_version"`
		Comparable bool     `json:"comparable"`
		Rows       []row    `json:"experiments"`
		Caveats    []string `json:"caveats"`
	}{"korix/recorded-comparison-v1alpha1", false, rows, []string{"Side-by-side recorded evidence only; input order preserved, no winner or ranking.", "App/source/image/fault/check/budget/model equivalence and independent repetitions are not established.", "Attempt counts are retries, not independent repeated trials or success-rate estimates.", "Unknown or incomplete usage remains null; provider-reported cost is not a current bill.", "No fresh runtime, reset, sandbox, grading or autonomous quality verification; private paths, prompts and labels omitted."}}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e := enc.Encode(response); e != nil {
		return 3
	}
	return 0
}
