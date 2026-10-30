package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWorkloadBaselineAndRepairGate(t *testing.T) {
	f := newFake()
	f.srv.Close()
	calls := 0
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if !f.healthy.Load() {
			w.WriteHeader(500)
		}
	}))
	input := strings.Replace(y, "checks:", "workload: {checks: [h], samples: 2, interval: 1s}\nchecks:", 1)
	// Resolve actual fixture check name instead of silently testing empty traffic.
	s := scen(t, y)
	input = strings.Replace(input, "checks: [h]", "checks: ["+s.Checks[0].ID+"]", 1)
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, input), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
	if err != nil || !res.Passed || res.BaselineWorkload == nil || res.RepairWorkload == nil || res.BaselineWorkload.Requests != 2 || res.RepairWorkload.Requests != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if calls < 7 {
		t.Fatal("workload did not make actual requests", calls)
	}
	if f.torndown.Load() != 1 {
		t.Fatal("cleanup")
	}
}

func TestSpanningWorkloadRunsDuringNativeRepairAndDoesNotGradeExpectedOutage(t *testing.T) {
	f := newFake()
	s := scen(t, y)
	s.Limits.Agent = scenario.Duration{Duration: 5 * time.Second}
	s.Limits.Grade = scenario.Duration{Duration: 5 * time.Second}
	s.Workload = &scenario.Workload{DuringRepair: true, MaxDuringSamples: 5, Samples: 2, Interval: scenario.Duration{Duration: time.Second}, Checks: []string{s.Checks[0].ID}}
	l, path := led(t)
	res, e := Run(context.Background(), s, f, fnAgent(func(context.Context) error {
		time.Sleep(1200 * time.Millisecond)
		f.healthy.Store(true)
		time.Sleep(1100 * time.Millisecond)
		return nil
	}), l)
	if e != nil || !res.Passed || res.DuringWorkload == nil || !res.DuringWorkload.Verified || res.DuringWorkload.Failed < 1 || res.DuringWorkload.Samples < 3 || !res.DuringWorkload.Stopped {
		t.Fatal(res, e)
	}
	records, e := ledger.Read(path)
	if e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, r := range records {
		if r.Event == "sample" {
			count++
			if r.Requests != 1 || r.Sample != count {
				t.Fatal(r)
			}
		}
	}
	if count != res.DuringWorkload.Samples {
		t.Fatal("sample durability gap", count)
	}
}

func TestSpanningEvidenceFailurePreventsInjectionAndAgent(t *testing.T) {
	f := newFake()
	s := scen(t, y)
	s.Workload = &scenario.Workload{DuringRepair: true, MaxDuringSamples: 5, Samples: 2, Interval: scenario.Duration{Duration: time.Second}, Checks: []string{s.Checks[0].ID}}
	s.Limits.Grade = scenario.Duration{Duration: 5 * time.Second}
	l, _ := led(t)
	l.Observe(func(r ledger.Record) error {
		if r.Event == "sample" {
			return errors.New("durable observer failed")
		}
		return nil
	})
	called := false
	res, e := Run(context.Background(), s, f, fnAgent(func(context.Context) error { called = true; return nil }), l)
	if e == nil || res.Scored || res.Passed || res.Reason != "during_workload_unverifiable" || called || len(res.Injections) != 0 || f.torndown.Load() != 1 {
		t.Fatal(res, e, called)
	}
}

func TestSpanningEvidenceBecomesUnknownDuringAgentStopsBeforeMoreRepair(t *testing.T) {
	f := newFake()
	s := scen(t, y)
	s.Limits.Agent = scenario.Duration{Duration: 5 * time.Second}
	s.Limits.Grade = scenario.Duration{Duration: 5 * time.Second}
	s.Workload = &scenario.Workload{DuringRepair: true, MaxDuringSamples: 5, Samples: 2, Interval: scenario.Duration{Duration: time.Second}, Checks: []string{s.Checks[0].ID}}
	l, _ := led(t)
	l.Observe(func(r ledger.Record) error {
		if r.Event == "sample" && r.Sample == 2 {
			return errors.New("observation sink disappeared")
		}
		return nil
	})
	stopped := false
	effect := false
	res, e := Run(context.Background(), s, f, fnAgent(func(c context.Context) error {
		select {
		case <-c.Done():
			stopped = true
			return c.Err()
		case <-time.After(3 * time.Second):
			effect = true
			f.healthy.Store(true)
			return nil
		}
	}), l)
	if e == nil || !stopped || effect || res.Scored || res.Passed || res.Reason != "during_workload_unverifiable" || f.torndown.Load() != 1 {
		t.Fatal(res, e, stopped, effect)
	}
}
