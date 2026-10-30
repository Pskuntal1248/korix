// Package workload implements bounded, sequential HTTP observations of the
// current test app. No arbitrary traffic origin, redirects or concurrency.
package workload

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

type Report struct {
	Samples  int              `json:"samples"`
	Requests int              `json:"requests"`
	Failed   int              `json:"failed"`
	Passed   bool             `json:"passed"`
	Elapsed  string           `json:"elapsed"`
	Verdicts []checks.Verdict `json:"verdicts"`
}

// Measure samples configured hidden checks at a low maximum rate. GetEnv is
// refreshed for every sample so container recreation cannot leave a stale port.
// Caller phase context bounds the entire measurement. It is not a load/stress
// test or proof of uninterrupted service between samples.
func Measure(ctx context.Context, s *scenario.Scenario, getEnv func() *checks.Env) (*Report, error) {
	w := s.Workload
	if w == nil {
		return nil, nil
	}
	if w.Samples < 2 || w.Samples > 10 || len(w.Checks) < 1 || len(w.Checks) > 4 || w.Interval.Duration < time.Second || w.Interval.Duration > 5*time.Second || time.Duration(w.Samples-1)*w.Interval.Duration > 20*time.Second {
		return nil, fmt.Errorf("workload: invalid sampling bounds")
	}
	start := time.Now()
	out := &Report{Passed: true}
	ids := map[string]bool{}
	for _, id := range w.Checks {
		if id == "" || ids[id] {
			return out, errors.New("workload: unique explicit checks required")
		}
		ids[id] = true
	}
	var selected []scenario.Check
	for _, c := range s.Checks {
		if ids[c.ID] {
			if c.Type != scenario.CheckHTTP {
				return out, errors.New("workload: only explicit HTTP checks supported")
			}
			selected = append(selected, c)
		}
	}
	if len(selected) != len(ids) {
		return out, errors.New("workload: selected checks missing or duplicated")
	}
	for n := 0; n < w.Samples; n++ {
		if n > 0 {
			select {
			case <-time.After(w.Interval.Duration):
			case <-ctx.Done():
				return out, ctx.Err()
			}
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		source := getEnv()
		if source == nil {
			return out, errors.New("workload: app environment unavailable")
		}
		env := *source
		// Use request context plus timeout and a nonredirecting client, never an
		// app-controlled redirect to an external/private service.
		env.Client = &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		v := checks.EvaluateOnce(c, &env, selected)
		cancel()
		if len(v.Infra) > 0 {
			return out, errors.New("workload: application observation infrastructure unavailable")
		}
		out.Samples++
		out.Verdicts = append(out.Verdicts, v)
		for _, r := range v.Results {
			out.Requests++
			if !r.Passed {
				out.Failed++
				out.Passed = false
			}
		}
		out.Elapsed = time.Since(start).Round(time.Millisecond).String()
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
	}
	return out, nil
}
