package scenario

import (
	"strings"
	"testing"
)

func TestServiceEnvScopeValidation(t *testing.T) {
	s := parse(t, base)
	s.Agent.Tools = []string{"set_service_env", "submit"}
	s.App.Build = nil
	s.App.Compose = &Compose{File: "compose.yaml", Service: "api", Port: 8080}
	s.Agent.AllowedServices = []string{"db"}
	s.Agent.ServiceEnvKeys = map[string][]string{"db": {"MODE"}}
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, keys := range []map[string][]string{nil, {"api": {"MODE"}}, {"db": {"PASSWORD"}}, {"db": {"KORIX_X"}}, {"db": {"MODE", "MODE"}}, {"db": {}}} {
		s.Agent.ServiceEnvKeys = keys
		if e := s.Validate(); e == nil {
			t.Fatal("bad write scope accepted", keys)
		} else if !strings.Contains(e.Error(), "serviceEnvKeys") {
			t.Fatal(e)
		}
	}
}
