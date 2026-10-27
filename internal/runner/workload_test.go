package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
