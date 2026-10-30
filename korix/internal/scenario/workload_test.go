package scenario

import (
	"strings"
	"testing"
	"time"
)

func TestWorkloadBounds(t *testing.T) {
	for _, w := range []*Workload{{Samples: 100, Checks: []string{"up"}, Interval: Duration{Duration: time.Second}}, {Samples: 2, Checks: []string{"up"}, Interval: Duration{Duration: time.Millisecond}}, {Samples: 2, Checks: []string{"missing"}, Interval: Duration{Duration: time.Second}}, {Samples: 2, Checks: []string{"up", "up"}, Interval: Duration{Duration: time.Second}}} {
		s := incidentInput()
		s.Workload = w
		err := s.Validate()
		if err == nil || !strings.Contains(err.Error(), "workload") {
			t.Fatalf("accepted%+v %v", w, err)
		}
	}
}

func TestNetworkIsolationNoCallerNetworkParams(t *testing.T) {
	s := incidentInput()
	s.Mode = ModeCustomFault
	s.Incident = nil
	s.Faults = []Fault{{ID: "isolated", Type: FaultNetworkIsolation, Target: "db", Params: map[string]string{"network": "host"}}}
	if e := s.Validate(); e == nil || !strings.Contains(e.Error(), "network_isolation") {
		t.Fatal("caller network params accepted", e)
	}
}

func TestRestartProbeBounds(t *testing.T) {
	for _, ids := range [][]string{{"app", "app"}, {"other"}, {"app", "a", "b", "c", "d"}} {
		s := incidentInput()
		s.RestartProbe = ids
		if e := s.Validate(); e == nil {
			t.Fatal(ids)
		}
	}
}

func TestCPUQuotaBoundsAndLatencySchema(t *testing.T) {
	for _, v := range []string{"0", "0.001", "65", "NaN", "1e-2", "-1", "0.01;host"} {
		if _, e := CPUQuota(Fault{Params: map[string]string{"cpu": v}}); e == nil {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"0.01", "0.05", "1.25"} {
		if _, e := CPUQuota(Fault{Params: map[string]string{"cpu": v}}); e != nil {
			t.Fatal(v, e)
		}
	}
	s := incidentInput()
	s.Checks[0].MaxElapsed.Duration = -time.Second
	if e := s.Validate(); e == nil {
		t.Fatal("negative latency")
	}
}
