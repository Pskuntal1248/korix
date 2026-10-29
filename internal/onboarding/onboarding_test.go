package onboarding

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

func owned(t *testing.T) (Profile, string, string) {
	t.Helper()
	root := t.TempDir()
	compose := `services:
  web:
    image: owned-http:test
    expose: [8080]
    x-korix-readiness: /ready
  worker:
    image: owned-worker:test
    expose: [9090]
    x-korix-readiness: /health
`
	os.WriteFile(filepath.Join(root, "compose.yaml"), []byte(compose), 0600)
	os.Mkdir(filepath.Join(root, "repair-agent"), 0700)
	os.WriteFile(filepath.Join(root, "repair-agent", "Dockerfile"), []byte("FROM python:3.12-alpine\n"), 0600)
	policy := filepath.Join(t.TempDir(), "policy.json")
	b, e := os.ReadFile("../../test/multiservice/runtime-policy.json")
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(policy, b, 0600)
	d := scenario.Duration{Duration: time.Minute}
	return Profile{APIVersion: Version, Name: "owned-app", Compose: "compose.yaml", Primary: "web", Incident: scenario.Incident{ID: "dependency-process-crash", Version: "1", Target: "worker", ExpectedCheck: "business"}, Agent: &scenario.Agent{Runtime: "command", Entrypoint: "python /agent/agent.py", Build: &scenario.AgentBuild{Context: "repair-agent"}, Tools: []string{"service_status", "restart_service", "submit"}, AllowedServices: []string{"worker"}, Task: "Investigate unavailable operation; do not guess data correctness."}, Checks: []scenario.Check{{ID: "business", Type: scenario.CheckHTTP, Path: "/business", Body: "owned-response"}, {ID: "preserved", Type: scenario.CheckHTTP, Path: "/independent", JSONEquals: `{"value":"private-baseline"}`}}, Preserve: []string{"preserved"}, Limits: scenario.Limits{Setup: d, Agent: d, Grade: d, Teardown: d}}, root, policy
}
func TestOwnedAppCompileDoesNotSubstituteFixtureOrInventChecks(t *testing.T) {
	p, root, policy := owned(t)
	raw, e := yaml.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	parsed, e := Parse(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	c, e := Compile(parsed, root, policy)
	if e != nil {
		t.Fatal(e)
	}
	if !c.Admission.Runnable || c.Scenario.App.Compose.Service != "web" || c.Scenario.App.Compose.Port != 8080 || c.Scenario.App.Health.Path != "/ready" || c.Scenario.Agent.LLM != nil || c.Scenario.Checks[0].Body != "owned-response" || c.Scenario.Checks[1].JSONEquals != p.Checks[1].JSONEquals {
		t.Fatal(c)
	}
	b, _ := yaml.Marshal(c.Scenario)
	if strings.Contains(string(b), "test/multiservice") || strings.Contains(string(b), "CHANGE-ME") {
		t.Fatal(string(b))
	}
	resolved, _, e := c.Scenario.ResolveIncident()
	if e != nil || len(resolved.Faults) != 1 || resolved.Faults[0].Target != "worker" {
		t.Fatal(e)
	}
}
func TestOnboardingRejectsMissingUnsupportedAndAmbiguousInputs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Profile, string)
	}{
		{"unknown version", func(p *Profile, _ string) { p.APIVersion = "unknown" }},
		{"missing preservation", func(p *Profile, _ string) { p.Preserve = nil }},
		{"primary missing", func(p *Profile, _ string) { p.Primary = "unknown" }},
		{"missing explicit checks", func(p *Profile, _ string) { p.Checks = nil }},
		{"unpinned incident", func(p *Profile, _ string) { p.Incident.Version = "" }},
		{"wrong target", func(p *Profile, _ string) { p.Incident.Target = "unknown" }},
		{"unsupported compose", func(_ *Profile, r string) {
			os.WriteFile(filepath.Join(r, "compose.yaml"), []byte("services:\n  web:\n    image: owned:test\n    privileged: true\n"), 0600)
		}},
		{"outside build", func(p *Profile, _ string) { p.Agent.Build.Context = "../outside" }},
		{"no agent", func(p *Profile, _ string) { p.Agent = nil }},
		{"wrong expected check", func(p *Profile, _ string) { p.Incident.ExpectedCheck = "absent" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, r, policy := owned(t)
			tc.change(&p, r)
			if _, e := Compile(p, r, policy); e == nil {
				t.Fatal("accepted")
			}
		})
	}
	for _, raw := range []string{"apiVersion: x\nunknown: true\n", "name: &name x\nprimary: *name\n", "name: x\n---\nname: y\n", strings.Repeat("x", (1<<20)+1)} {
		if _, e := Parse(strings.NewReader(raw)); e == nil {
			t.Fatal("accepted malformed profile")
		}
	}
}

// Existing broad config/data/restart contracts survive the new input route.
func TestExistingJSONDataWorkIncidentRoundTripsThroughOnboarding(t *testing.T) {
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Load(filepath.Join(root, "test/multiservice/json-incident-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	p := Profile{APIVersion: Version, Name: s.Metadata.Name, Compose: s.App.Compose.File, Primary: s.App.Compose.Service, Incident: *s.Incident, Agent: s.Agent, Checks: s.Checks, Preserve: s.Preserve, Config: s.App.Config, Data: s.App.Data, Restart: s.RestartProbe, Limits: s.Limits}
	compiled, e := Compile(p, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
	if e != nil {
		t.Fatal(e)
	}
	before, _ := yaml.Marshal(s)
	after, _ := yaml.Marshal(compiled.Scenario)
	if !bytes.Equal(before, after) {
		t.Fatal("onboarding altered explicit shared-engine contract")
	}
}

func singleOwned(t *testing.T, build bool) (Profile, string) {
	p, root, _ := owned(t)
	p.Compose = ""
	p.Primary = ""
	p.Single = &Single{Image: "owned-api:test", Port: 8080, Health: scenario.Health{Path: "/ready"}}
	if build {
		os.Mkdir(filepath.Join(root, "web"), 0700)
		os.WriteFile(filepath.Join(root, "web/Dockerfile"), []byte("FROM scratch\n"), 0600)
		p.Single.Image = ""
		p.Single.Port = 0
		p.Single.Build = &scenario.Build{Context: "web", Port: 8080}
	}
	p.Incident = scenario.Incident{ID: "service-process-crash", Version: "1", Target: "app", ExpectedCheck: "business"}
	p.Agent.Tools = []string{"http_get", "restart_app", "submit"}
	p.Agent.AllowedServices = nil
	return p, root
}
func TestOwnedSingleImageAndDockerfileCompileThroughSameAdmission(t *testing.T) {
	for _, build := range []bool{false, true} {
		p, root := singleOwned(t, build)
		raw, _ := yaml.Marshal(p)
		parsed, e := Parse(bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		c, e := Compile(parsed, root, "")
		if e != nil {
			t.Fatal(e)
		}
		if c.Admission.Runtime != "docker-single" || !c.Admission.Runnable || c.Scenario.App.Compose != nil || c.Scenario.App.Health.Path != "/ready" || c.Scenario.Checks[0].Body != "owned-response" || c.Scenario.Agent.LLM != nil {
			t.Fatal(c)
		}
		if build && c.Scenario.App.Build.Context != "web" || !build && c.Scenario.App.Image != "owned-api:test" {
			t.Fatal(c.Scenario.App)
		}
		before, _ := yaml.Marshal(c.Scenario)
		again, e := scenario.Parse(bytes.NewReader(before))
		if e != nil {
			t.Fatal(e)
		}
		after, _ := yaml.Marshal(again)
		if !bytes.Equal(before, after) {
			t.Fatal("single roundtrip changed")
		}
	}
}
func TestSingleOnboardingRejectsAmbiguousMissingAndGraphOnlyInputs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Profile)
	}{
		{"compose also", func(p *Profile) { p.Compose = "compose.yaml" }},
		{"primary also", func(p *Profile) { p.Primary = "app" }},
		{"missing readiness", func(p *Profile) { p.Single.Health.Path = "" }},
		{"missing image", func(p *Profile) { p.Single.Image = "" }},
		{"both sources", func(p *Profile) { p.Single.Build = &scenario.Build{Context: "web", Port: 8080} }},
		{"missing port", func(p *Profile) { p.Single.Port = 0 }},
		{"dependency incident", func(p *Profile) { p.Incident.ID = "dependency-process-crash"; p.Incident.Target = "worker" }},
		{"graph data", func(p *Profile) { p.Data = &scenario.Data{} }},
		{"unsafe writable", func(p *Profile) { p.Single.WritablePaths = []string{"/"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, root := singleOwned(t, false)
			tc.change(&p)
			if _, e := Compile(p, root, ""); e == nil {
				t.Fatal("accepted")
			}
		})
	}
	p, root := singleOwned(t, true)
	p.Single.Port = 8080
	if _, e := Compile(p, root, ""); e == nil {
		t.Fatal("ambiguous port accepted")
	}
	p, root = singleOwned(t, false)
	if _, e := Compile(p, root, "some-policy.json"); e == nil {
		t.Fatal("ignored policy")
	}
}

func TestOwnAppDiagnosisIsIndependentAndRequiresSubmissionTool(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/diagnosis-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	p := Profile{APIVersion: Version, Name: s.Metadata.Name, Compose: s.App.Compose.File, Primary: s.App.Compose.Service, Incident: *s.Incident, Agent: s.Agent, Checks: s.Checks, Preserve: s.Preserve, Config: s.App.Config, Data: s.App.Data, Restart: s.RestartProbe, Limits: s.Limits, Diagnosis: s.Diagnosis}
	compiled, e := Compile(p, "../..", "../../test/multiservice/runtime-policy.json")
	if e != nil || compiled.Scenario.Diagnosis == nil || *compiled.Scenario.Diagnosis != *s.Diagnosis {
		t.Fatal(compiled, e)
	}
	tools := []string{}
	for _, tool := range p.Agent.Tools {
		if tool != "submit_diagnosis" {
			tools = append(tools, tool)
		}
	}
	p.Agent.Tools = tools
	if _, e = Compile(p, "../..", "../../test/multiservice/runtime-policy.json"); e == nil {
		t.Fatal("missing diagnostic submission contract accepted")
	}
}

// Regression: the single adapter must refuse a runtime policy that carries
// no scored-admission declaration (a policy file must never silently imply
// resource admission on the unguarded single path), while passing through
// when an explicit scored block is present (covered end-to-end by
// cmd/korix TestExperimentChainJoinsInferenceThroughRunner).
func TestSingleOnboardingRejectsNonScoredPolicy(t *testing.T) {
	p, root := singleOwned(t, false)
	dir := t.TempDir()
	pol := application.Policy{
		PerService: application.Resources{MemoryMiB: 1024, CPU: 2, PIDs: 256, TmpfsMiB: 128},
		Total:      application.Resources{MemoryMiB: 2048, CPU: 4, PIDs: 512, TmpfsMiB: 256},
		Defaults:   application.Resources{MemoryMiB: 256, CPU: 1, PIDs: 128, TmpfsMiB: 64},
	}
	pb, _ := json.Marshal(pol)
	pp := filepath.Join(dir, "policy.json")
	if e := os.WriteFile(pp, pb, 0o600); e != nil {
		t.Fatal(e)
	}
	if _, e := Compile(p, root, pp); e == nil || !strings.Contains(e.Error(), "only scored-admission policy") {
		t.Fatalf("non-scored policy must refuse on the single path: %v", e)
	}
}
