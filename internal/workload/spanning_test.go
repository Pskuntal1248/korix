package workload

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpanningCapturesFailuresWithoutGradingAndStops(t *testing.T) {
	var status atomic.Int64
	status.Store(200)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(int(status.Load())) }))
	defer server.Close()
	s := &scenario.Scenario{Checks: []scenario.Check{{ID: "operation", Type: scenario.CheckHTTP, Path: "/"}}, Workload: &scenario.Workload{DuringRepair: true, MaxDuringSamples: 2, Checks: []string{"operation"}, Interval: scenario.Duration{Duration: time.Second}}}
	sink := []Sample{}
	w, e := StartSpanning(context.Background(), s, func() *checks.Env { return &checks.Env{BaseURL: server.URL} }, func(v Sample) error { sink = append(sink, v); return nil })
	if e != nil {
		t.Fatal(e)
	}
	status.Store(503)
	<-w.done
	r, e := w.Stop()
	if e != nil || !r.Verified || !r.Stopped || !r.BudgetExhausted || r.Samples != 2 || r.Failed != 1 || len(sink) != 2 {
		t.Fatal(r, e)
	}
	r2, e := w.Stop()
	if e != nil || r2 != r {
		t.Fatal("stop not idempotent")
	}
}
func TestSpanningSinkAndObserverFailureNeverVerify(t *testing.T) {
	for _, mode := range []string{"sink", "observer"} {
		t.Run(mode, func(t *testing.T) {
			s := &scenario.Scenario{Checks: []scenario.Check{{ID: "operation", Type: scenario.CheckHTTP, Path: "/"}}, Workload: &scenario.Workload{DuringRepair: true, MaxDuringSamples: 2, Checks: []string{"operation"}, Interval: scenario.Duration{Duration: time.Second}}}
			w, e := StartSpanning(context.Background(), s, func() *checks.Env {
				if mode == "observer" {
					return nil
				}
				return &checks.Env{BaseURL: "http://127.0.0.1:1"}
			}, func(Sample) error { return errors.New("sink") })
			if e == nil {
				t.Fatal("false evidence")
			}
			r, _ := w.Stop()
			if r.Verified || !r.Stopped {
				t.Fatal(r)
			}
		})
	}
}
