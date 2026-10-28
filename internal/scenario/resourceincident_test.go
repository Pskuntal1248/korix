package scenario

import (
	"os"
	"strings"
	"testing"
)

func TestResourceIncidentRequiresExplicitBindingAndKeepsSourceLimits(t *testing.T) {
	for _, kind := range []string{"network", "cpu"} {
		for _, mode := range []string{"ok", "unknown-version", "primary", "missing-service-grant", "missing-tool", "missing-submit", "missing-preserve", "same-symptom", "wrong-key", "bad-value"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				file := "network-isolation-scenario.yaml"
				id := "dependency-network-isolation"
				key, value := "", ""
				if kind == "cpu" {
					file = "cpu-quota-scenario.yaml"
					id = "dependency-cpu-quota"
					key = "cpu"
					value = "0.05"
				}
				raw, e := os.ReadFile("../../test/multiservice/" + file)
				if e != nil {
					t.Fatal(e)
				}
				s, e := Parse(strings.NewReader(string(raw)))
				if e != nil {
					t.Fatal(e)
				}
				s.Mode = ModeIncidentLibrary
				s.Faults = nil
				s.Incident = &Incident{ID: id, Version: "1", Target: "db", Key: key, Value: value, ExpectedCheck: "up"}
				switch mode {
				case "unknown-version":
					s.Incident.Version = "2"
				case "primary":
					s.Incident.Target = "api"
				case "missing-service-grant":
					s.Agent.AllowedServices = nil
				case "missing-tool":
					s.Agent.Tools = []string{"submit"}
				case "missing-submit":
					if kind == "cpu" {
						s.Agent.Tools = []string{"restore_service_cpu"}
					} else {
						s.Agent.Tools = []string{"reconnect_service"}
					}
				case "missing-preserve":
					s.Preserve = nil
				case "same-symptom":
					s.Preserve = []string{"up"}
				case "wrong-key":
					s.Incident.Key = "other"
				case "bad-value":
					s.Incident.Value = "unbounded"
				}
				out, r, e := s.ResolveIncident()
				if mode != "ok" {
					if e == nil {
						t.Fatal("accepted invalid resource binding")
					}
					return
				}
				if e != nil || out == s || s.Mode != ModeIncidentLibrary || len(s.Faults) != 0 || r.Version != "1" || !strings.Contains(r.Fidelity, "Not ") || out.Faults[0].Target != "db" || out.Faults[0].Expect[0] != "up" {
					t.Fatal(out, r, e)
				}
			})
		}
	}
}
