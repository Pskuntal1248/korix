package scenario

import (
	"strings"
	"testing"
)

func dependencyConfig() *Scenario {
	s := incidentInput()
	s.App = App{Compose: &Compose{File: "compose.yaml", Service: "api", Port: 8080}}
	s.Incident = &Incident{ID: "dependency-config-invalid", Version: "1", Target: "db", Key: "RECORDS_MODE", Value: "broken", ExpectedCheck: "up"}
	s.Agent.Tools = []string{"service_http_get", "set_service_env", "submit"}
	s.Agent.AllowedServices = []string{"db"}
	s.Agent.ServiceEnvKeys = map[string][]string{"db": {"RECORDS_MODE"}}
	return s
}
func TestDependencyConfigRecipeScopeAndProvenance(t *testing.T) {
	s := dependencyConfig()
	out, r, e := s.ResolveIncident()
	if e != nil || out.Faults[0].Target != "db" || out.Faults[0].Type != FaultConfigFailure || out.Faults[0].Expect[0] != "up" || !strings.Contains(r.Fidelity, "Not the Otel") || s.Incident == nil {
		t.Fatal(out, r, e)
	}
	for _, mutate := range []func(*Scenario){func(s *Scenario) { s.Incident.Target = "api" }, func(s *Scenario) { s.Agent.AllowedServices = nil }, func(s *Scenario) { s.Agent.ServiceEnvKeys = nil }, func(s *Scenario) { s.Agent.Tools = []string{"submit"} }, func(s *Scenario) { s.Incident.Key = "PASSWORD" }, func(s *Scenario) { s.Incident.ExpectedCheck = "missing" }, func(s *Scenario) { s.Incident.Version = "2" }} {
		s := dependencyConfig()
		mutate(s)
		if _, _, e := s.ResolveIncident(); e == nil {
			t.Fatal("unsupported binding accepted")
		}
	}
}
