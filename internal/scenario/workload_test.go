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
