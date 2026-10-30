package scenario

import "testing"

func TestServiceHTTPRequiresExplicitGraphScope(t *testing.T) {
	s := parse(t, base)
	s.Agent.Tools = []string{"service_http_get", "submit"}
	if e := s.Validate(); e == nil {
		t.Fatal("single app accepted graph service tool")
	}
	s.App.Build = nil
	s.App.Compose = &Compose{File: "compose.yaml", Service: "api", Port: 8080}
	if e := s.Validate(); e == nil {
		t.Fatal("missing scope accepted")
	}
	s.Agent.AllowedServices = []string{"db"}
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
}
