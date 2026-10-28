package scenario

import (
	"os"
	"strings"
	"testing"
)

func incidentInput() *Scenario {
	return &Scenario{Mode: ModeIncidentLibrary, App: App{Image: "test", Port: 8080}, Incident: &Incident{ID: "config-propagation-invalid", Version: "1", Target: "app", Key: "APP_MODE", Value: "broken", ExpectedCheck: "up"}, Agent: &Agent{Tools: []string{"get_env", "set_env", "submit"}, VisibleEnv: []string{"APP_MODE"}}, Checks: []Check{{ID: "up", Type: CheckHTTP, Path: "/"}}}
}
func TestIncidentCompiler(t *testing.T) {
	s := incidentInput()
	out, r, err := s.ResolveIncident()
	if err != nil {
		t.Fatal(err)
	}
	if out == s || s.Mode != ModeIncidentLibrary || len(s.Faults) != 0 || out.Mode != ModeCustomFault || out.Incident != nil {
		t.Fatal("input mutation or unresolved output")
	}
	if r.Version != "1" || !strings.Contains(r.Fidelity, "does not reproduce") || out.Faults[0].Expect[0] != "up" {
		t.Fatal("provenance/symptom lost")
	}
	out.Faults[0].Params["value"] = "changed"
	if s.Incident.Value != "broken" {
		t.Fatal("alias")
	}
}
func TestIncidentRejectsUnsupportedBinding(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Scenario)
	}{
		{"unknown", func(s *Scenario) { s.Incident.ID = "unknown" }},
		{"unversioned", func(s *Scenario) { s.Incident.Version = "" }},
		{"compose", func(s *Scenario) { s.App.Compose = &Compose{} }},
		{"data", func(s *Scenario) { s.App.Data = &Data{} }},
		{"target", func(s *Scenario) { s.Incident.Target = "db" }},
		{"missing symptom", func(s *Scenario) { s.Incident.ExpectedCheck = "missing" }},
		{"invalid key", func(s *Scenario) { s.Incident.Key = "x;rm" }},
		{"hidden key", func(s *Scenario) { s.Agent.VisibleEnv = nil }},
		{"no repair tool", func(s *Scenario) { s.Agent.Tools = []string{"submit"} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := incidentInput()
			tc.mutate(s)
			if _, _, err := s.ResolveIncident(); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestGraphIncidentVersionIsExplicit(t *testing.T) {
	s := incidentInput()
	s.App = App{Compose: &Compose{File: "compose.yaml", Service: "api", Port: 8080}}
	s.Incident.Target = "api"
	if _, _, e := s.ResolveIncident(); e == nil {
		t.Fatal("v1 silently expanded")
	}
	s.Incident.Version = "2"
	out, recipe, e := s.ResolveIncident()
	if e != nil || recipe.Version != "2" || out.Faults[0].Target != "api" {
		t.Fatal(out, recipe, e)
	}
	s.Incident.Target = "db"
	if _, _, e = s.ResolveIncident(); e == nil {
		t.Fatal("nonprimary repair scope accepted")
	}
}

func TestProcessCrashIncidentUsesSharedFaultAndRequiresScopedRepair(t *testing.T) {
	s := incidentInput()
	s.Incident = &Incident{ID: "service-process-crash", Version: "1", Target: "app", ExpectedCheck: "up"}
	s.Agent.Tools = []string{"restart_app", "submit"}
	out, r, e := s.ResolveIncident()
	if e != nil || r.ID != "service-process-crash" || out.Faults[0].Type != FaultProcessKill || out.Faults[0].Expect[0] != "up" {
		t.Fatal(out, r, e)
	}
	if s.Mode != ModeIncidentLibrary || len(s.Faults) != 0 {
		t.Fatal("input mutated")
	}
	s.Agent.Tools = []string{"set_env", "submit"}
	if _, _, e = s.ResolveIncident(); e == nil {
		t.Fatal("accepted without restart")
	}
}

func TestDependencyRecipeBindsExplicitServiceScope(t *testing.T) {
	s := incidentInput()
	s.App = App{Compose: &Compose{File: "compose.yaml", Service: "api", Port: 8080}}
	s.Incident = &Incident{ID: "dependency-process-crash", Version: "1", Target: "db", ExpectedCheck: "up"}
	s.Agent.Tools = []string{"service_status", "restart_service", "submit"}
	s.Agent.AllowedServices = []string{"db"}
	out, r, e := s.ResolveIncident()
	if e != nil || r.ID != "dependency-process-crash" || out.Faults[0].Target != "db" {
		t.Fatal(out, r, e)
	}
	s.Agent.AllowedServices = nil
	if _, _, e = s.ResolveIncident(); e == nil {
		t.Fatal("implicit dependency grant")
	}
}

func TestJSONConfigIncidentBindsOnlyDeclaredRepairAndLeavesInputUnchanged(t *testing.T) {
	raw, e := os.ReadFile("../../test/multiservice/json-incident-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	load := func() *Scenario {
		s, e := Parse(strings.NewReader(string(raw)))
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := load()
	out, recipe, e := s.ResolveIncident()
	if e != nil || recipe.ID != "dependency-json-config-invalid" || !strings.Contains(recipe.Fidelity, "Not Kubernetes") || out.Faults[0].ConfigSource() != "file" || out.Faults[0].Params["file"] != "declared-json" || out.Faults[0].Expect[0] != "up" {
		t.Fatal(out, recipe, e)
	}
	out.Faults[0].Params["value"] = "changed"
	if s.Incident.Value != "broken" || s.Mode != ModeIncidentLibrary || len(s.Faults) != 0 {
		t.Fatal("input mutated")
	}
	for _, change := range []func(*Scenario){func(s *Scenario) { s.Incident.Target = "api" }, func(s *Scenario) { s.Incident.Key = "UNDECLARED" }, func(s *Scenario) { s.Incident.Value = "ok" }, func(s *Scenario) { s.Agent.ServiceConfigKeys = nil }, func(s *Scenario) { s.Incident.ExpectedCheck = "absent" }, func(s *Scenario) { s.App.Config = nil }, func(s *Scenario) { s.Agent.Tools = []string{"submit"} }} {
		s = load()
		change(s)
		if _, _, e := s.ResolveIncident(); e == nil {
			t.Fatal("invalid binding accepted")
		}
	}
}
