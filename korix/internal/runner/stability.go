package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"time"
)

// Only booleans/counts persist here. Detailed earlier grade/data evidence remains
// separate. A missing optional backend oracle is never described as checked.
type StabilitySample struct {
	Sequence         int  `json:"sequence"`
	Passed           bool `json:"passed"`
	Checks           int  `json:"checks"`
	FailedChecks     int  `json:"failed_checks"`
	DataChecked      bool `json:"data_checked"`
	DataPassed       bool `json:"data_passed"`
	RuntimeChecked   bool `json:"runtime_checked"`
	RuntimePassed    bool `json:"runtime_passed"`
	LivenessChecked  bool `json:"liveness_checked"`
	LivenessPassed   bool `json:"liveness_passed"`
	ReadinessChecked bool `json:"readiness_checked"`
	ReadinessPassed  bool `json:"readiness_passed"`
}
type StabilityReport struct {
	Planned  int               `json:"planned"`
	Samples  int               `json:"samples"`
	Verified bool              `json:"verified"`
	Passed   bool              `json:"passed"`
	Elapsed  string            `json:"elapsed"`
	Rows     []StabilitySample `json:"rows"`
}

func observeStability(c context.Context, s *scenario.Scenario, b Backend, l *ledger.Ledger, out *StabilityReport) error {
	if s.Stability == nil || s.Stability.Samples < 2 || s.Stability.Samples > 10 || s.Stability.Interval.Duration < time.Second || s.Stability.Interval.Duration > 5*time.Second || time.Duration(s.Stability.Samples-1)*s.Stability.Interval.Duration > 20*time.Second {
		return errors.New("invalid stability bounds")
	}
	start := time.Now()
	defer func() { out.Elapsed = time.Since(start).Round(time.Millisecond).String() }()
	for n := 1; n <= s.Stability.Samples; n++ {
		if n > 1 {
			timer := time.NewTimer(s.Stability.Interval.Duration)
			select {
			case <-c.Done():
				timer.Stop()
				return c.Err()
			case <-timer.C:
			}
		}
		if e := c.Err(); e != nil {
			return e
		}
		row := StabilitySample{Sequence: n, Passed: true}
		failed := 0
		live, e := verifyServiceLiveness(c, b)
		if e != nil {
			return e
		}
		if live != nil {
			row.LivenessChecked = true
			row.LivenessPassed = live.Passed
			if !live.Passed {
				failed++
			}
		}
		ready, e := verifyServiceReadiness(c, b)
		if e != nil {
			return e
		}
		if ready != nil {
			row.ReadinessChecked = true
			row.ReadinessPassed = ready.Passed
			if !ready.Passed {
				failed++
			}
		}
		if s.App.Data != nil && (s.App.Data.Fresh != nil || s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing == "after-repair") {
			v, ok := b.(interface{ VerifyFreshWork(context.Context) error })
			if !ok {
				return errors.New("fresh stability adapter unavailable")
			}
			if e := v.VerifyFreshWork(c); e != nil {
				return e
			}
		}
		data, e := verifySeededData(c, b)
		if e != nil {
			return e
		}
		if s.App.Data != nil && data == nil {
			return errors.New("declared stability data oracle missing")
		}
		if data != nil {
			row.DataChecked = true
			row.DataPassed = data.Passed
			if !data.Passed {
				failed++
			}
		}
		inv, e := verifyRuntimeInvariants(c, b)
		if e != nil {
			return e
		}
		if inv != nil {
			row.RuntimeChecked = true
			row.RuntimePassed = inv.Passed
			if !inv.Passed {
				failed++
			}
		}
		env := b.CheckEnv()
		if env == nil {
			return errors.New("stability check environment unavailable")
		}
		v := checks.EvaluateOnce(c, env, s.Checks)
		if e := infraErr(v); e != nil {
			return e
		}
		if e := c.Err(); e != nil {
			return e
		}
		row.Checks = len(v.Results)
		if row.Checks != len(s.Checks) {
			return errors.New("stability checks incomplete")
		}
		for _, r := range v.Results {
			if !r.Passed {
				row.FailedChecks++
				failed++
			}
		}
		row.Passed = failed == 0
		constraints := row.Checks
		for _, checked := range []bool{row.LivenessChecked, row.ReadinessChecked, row.DataChecked, row.RuntimeChecked} {
			if checked {
				constraints++
			}
		}
		if e := l.StabilitySample(n, constraints, failed); e != nil {
			return e
		}
		out.Rows = append(out.Rows, row)
		out.Samples++
		if !row.Passed {
			out.Verified = true
			return nil
		}
	}
	out.Verified = true
	out.Passed = true
	return nil
}
