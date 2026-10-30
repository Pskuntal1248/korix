package main

import (
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/runner"
	"math"
)

// RecordedGrade projects independent check outcomes, not names, messages, data
// or evaluator definitions. Missing evidence remains null, never a zero score.
type recordedGrade struct {
	Baseline           *checkSummary           `json:"baseline"`
	Fault              *checkSummary           `json:"after_injection"`
	Final              *checkSummary           `json:"final"`
	Preservation       *checkSummary           `json:"preservation"`
	FaultManifested    *bool                   `json:"fault_manifested"`
	InjectionsApplied  int                     `json:"injections_applied"`
	Stability          *runner.StabilityReport `json:"stability"`
	InjectionsRecorded int                     `json:"injections_recorded"`
}
type checkSummary struct {
	Passed      bool     `json:"passed"`
	Score       *float64 `json:"weighted_score"`
	Checks      int      `json:"checks_recorded"`
	InfraErrors int      `json:"infra_errors_recorded"`
}

func summarizeChecks(v *checks.Verdict, score *float64) (*checkSummary, error) {
	if v == nil {
		return nil, nil
	}
	if (score != nil && (math.IsNaN(*score) || math.IsInf(*score, 0) || *score < 0 || *score > 100)) || len(v.Results) > 1000 || len(v.Infra) > 1000 {
		return nil, errors.New("invalid recorded check summary")
	}
	return &checkSummary{v.Passed, score, len(v.Results), len(v.Infra)}, nil
}
func projectRecordedGrade(r runner.Result, raw json.RawMessage) (recordedGrade, error) {
	var wire struct {
		Baseline     *struct{ Score *float64 }
		Fault        *struct{ Score *float64 } `json:"fault_verdict"`
		Final        *struct{ Score *float64 } `json:"verdict"`
		Preservation *struct{ Score *float64 }
	}
	if e := json.Unmarshal(raw, &wire); e != nil {
		return recordedGrade{}, e
	}
	score := func(v *struct{ Score *float64 }) *float64 {
		if v == nil {
			return nil
		}
		return v.Score
	}

	var g recordedGrade
	var e error
	g.FaultManifested = r.FaultManifested
	if r.Stability != nil {
		v := r.Stability
		if v.Planned < 2 || v.Planned > 10 || v.Samples < 0 || v.Samples > v.Planned || len(v.Rows) != v.Samples || v.Passed && (!v.Verified || v.Samples != v.Planned) {
			return g, errors.New("invalid recorded stability summary")
		}
		for i, row := range v.Rows {
			if row.Sequence != i+1 || row.Checks < 0 || row.Checks > 1000 || row.FailedChecks < 0 || row.FailedChecks > row.Checks {
				return g, errors.New("invalid recorded stability row")
			}
			failed := row.FailedChecks > 0 || (row.DataChecked && !row.DataPassed) || (row.RuntimeChecked && !row.RuntimePassed) || (row.LivenessChecked && !row.LivenessPassed) || (row.ReadinessChecked && !row.ReadinessPassed)
			if row.Passed == failed || v.Passed && !row.Passed {
				return g, errors.New("inconsistent recorded stability outcome")
			}
		}
		// Only typed booleans/counts; do not pass arbitrary elapsed text.
		cp := *v
		cp.Elapsed = ""
		g.Stability = &cp
	}
	if g.Baseline, e = summarizeChecks(r.Baseline, score(wire.Baseline)); e != nil {
		return g, e
	}
	if g.Fault, e = summarizeChecks(r.FaultVerdict, score(wire.Fault)); e != nil {
		return g, e
	}
	if g.Final, e = summarizeChecks(r.Verdict, score(wire.Final)); e != nil {
		return g, e
	}
	if g.Preservation, e = summarizeChecks(r.Preservation, score(wire.Preservation)); e != nil {
		return g, e
	}
	if len(r.Injections) > 100 {
		return g, errors.New("too many recorded injections")
	}
	for _, injection := range r.Injections {
		g.InjectionsRecorded++
		if injection.Applied {
			g.InjectionsApplied++
		}
	}
	return g, nil
}
