package scenario

import (
	"testing"
)

func TestUnsupportedRuntimeCompositionsArePureAndExplicit(t *testing.T) {
	isolate := Fault{ID: "network", Type: FaultNetworkIsolation, Target: "db"}
	cpu := Fault{ID: "quota", Type: FaultCPUQuota, Target: "db", Params: map[string]string{"cpu": "0.05"}}
	config := Fault{ID: "config", Type: FaultConfigFailure, Target: "db", Params: map[string]string{"source": "file", "file": "declared-json", "key": "MODE", "value": "broken"}}
	missing := Fault{ID: "missing", Type: FaultConfigKeyMissing, Target: "db", Params: map[string]string{"key": "MODE"}}
	process := Fault{ID: "stop", Type: FaultProcessKill, Target: "db"}
	for _, tc := range []struct {
		name   string
		faults []Fault
		ok     bool
	}{{"one-network", []Fault{isolate}, true}, {"repeat-network", []Fault{isolate, isolate}, false}, {"network-process", []Fault{isolate, process}, false}, {"network-config", []Fault{isolate, config}, false}, {"network-cpu", []Fault{isolate, cpu}, false}, {"config-missing-same-key", []Fault{config, missing}, false}, {"config-twice", []Fault{config, config}, false}, {"independent-services", []Fault{isolate, {ID: "second", Type: FaultNetworkIsolation, Target: "cache"}}, true}, {"different-json-keys", []Fault{config, {ID: "other", Type: FaultConfigKeyMissing, Target: "db", Params: map[string]string{"key": "OTHER"}}}, true}, {"config-and-process", []Fault{config, process}, true}} {
		t.Run(tc.name, func(t *testing.T) {
			if e := RuntimeFaultCombinations(tc.faults); (e == nil) != tc.ok {
				t.Fatal(e)
			}
		})
	}
}
