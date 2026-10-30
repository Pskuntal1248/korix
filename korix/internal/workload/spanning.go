package workload

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"sync"
	"time"
)

type Sample struct {
	Sequence            int    `json:"sequence"`
	At                  string `json:"at"`
	Requests            int    `json:"requests"`
	Failed              int    `json:"failed"`
	InfrastructureError bool   `json:"infrastructure_error"`
}
type SpanningReport struct {
	Verified        bool     `json:"verified"`
	Samples         int      `json:"samples"`
	Requests        int      `json:"requests"`
	Failed          int      `json:"failed"`
	BudgetExhausted bool     `json:"budget_exhausted"`
	Stopped         bool     `json:"stopped"`
	Rows            []Sample `json:"rows"`
}
type Spanning struct {
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
	report SpanningReport
	err    error
}

// StartSpanning samples immediately, then at a bounded cadence while the
// lifecycle injects/repairs. Failure responses are observations, not grades.
// Sink must durably acknowledge each value-free sample before the next one.
func StartSpanning(parent context.Context, s *scenario.Scenario, getEnv func() *checks.Env, sink func(Sample) error, onFailure ...func(error)) (*Spanning, error) {
	if len(onFailure) > 1 || len(onFailure) == 1 && onFailure[0] == nil {
		return nil, errors.New("one optional failure observer required")
	}
	if s.Workload == nil || !s.Workload.DuringRepair {
		return nil, nil
	}
	if s.Workload.MaxDuringSamples < 2 || s.Workload.MaxDuringSamples > 120 || s.Workload.Interval.Duration < time.Second || s.Workload.Interval.Duration > 5*time.Second || sink == nil {
		return nil, errors.New("invalid spanning workload bounds or sink")
	}
	ids := map[string]bool{}
	for _, id := range s.Workload.Checks {
		if id == "" || ids[id] {
			return nil, errors.New("spanning workload requires unique checks")
		}
		ids[id] = true
	}
	selected := []scenario.Check{}
	for _, c := range s.Checks {
		if ids[c.ID] {
			if c.Type != scenario.CheckHTTP {
				return nil, errors.New("spanning workload requires HTTP")
			}
			selected = append(selected, c)
		}
	}
	if len(selected) != len(ids) || len(selected) < 1 || len(selected) > 4 {
		return nil, errors.New("spanning workload selection invalid")
	}
	ctx, cancel := context.WithCancel(parent)
	w := &Spanning{cancel: cancel, done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		defer close(w.done)
		defer func() {
			w.report.Stopped = true
			if w.err != nil && len(onFailure) == 1 {
				onFailure[0](w.err)
			}
		}()
		for n := 0; n < s.Workload.MaxDuringSamples; n++ {
			if n > 0 {
				timer := time.NewTimer(s.Workload.Interval.Duration)
				select {
				case <-ctx.Done():
					timer.Stop()
					w.report.Verified = w.err == nil
					return
				case <-timer.C:
				}
			}
			if ctx.Err() != nil {
				w.report.Verified = w.err == nil
				return
			}
			source := getEnv()
			if source == nil {
				w.err = errors.New("spanning environment unavailable")
				if n == 0 {
					ready <- w.err
				}
				return
			}
			env := *source
			env.Client = &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			c, stop := context.WithTimeout(ctx, 2*time.Second)
			v := checks.EvaluateOnce(c, &env, selected)
			stop()
			if ctx.Err() != nil {
				if n == 0 {
					ready <- w.err
				}
				w.report.Verified = w.err == nil
				return
			}
			row := Sample{Sequence: n + 1, At: time.Now().UTC().Format(time.RFC3339Nano), Requests: len(v.Results), InfrastructureError: len(v.Infra) > 0}
			for _, r := range v.Results {
				if !r.Passed {
					row.Failed++
				}
			}
			if e := sink(row); e != nil {
				w.err = fmt.Errorf("spanning sample evidence unavailable")
				if n == 0 {
					ready <- w.err
				}
				return
			}
			w.report.Rows = append(w.report.Rows, row)
			w.report.Samples++
			w.report.Requests += row.Requests
			w.report.Failed += row.Failed
			if row.InfrastructureError {
				w.err = errors.New("spanning observation infrastructure unavailable")
				if n == 0 {
					ready <- w.err
				}
				return
			}
			if n == 0 {
				ready <- w.err
			}
		}
		w.report.BudgetExhausted = true
		w.report.Verified = true
	}()
	select {
	case initialErr := <-ready:
		if initialErr != nil {
			_, e := w.Stop()
			return w, e
		}
		return w, nil
	case <-parent.Done():
		_, e := w.Stop()
		if e != nil {
			return w, e
		}
		return w, parent.Err()
	}
}
func (w *Spanning) Stop() (*SpanningReport, error) {
	if w == nil {
		return nil, nil
	}
	w.once.Do(w.cancel)
	<-w.done
	return &w.report, w.err
}
