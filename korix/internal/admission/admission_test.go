package admission

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const basic = `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: admission}
mode: resilience
app: {image: app:test, port: 8080, health: {path: /health}}
faults: [{id: stop, type: process_kill, target: app}]
checks: [{id: health, type: http, path: /}]
limits: {setup: 1m, grade: 1s}
`

func parse(t *testing.T, s string) *scenario.Scenario {
	t.Helper()
	sc, e := scenario.Parse(strings.NewReader(s))
	if e != nil {
		t.Fatal(e)
	}
	return sc
}
func TestSingleAdmissionNoRuntimeNeeded(t *testing.T) {
	p, e := Compile(parse(t, basic), t.TempDir(), "")
	if e != nil || !p.Runnable || p.Graph != nil || p.Runtime != "docker-single" {
		t.Fatal(p, e)
	}
}
func TestUnsupportedFaultRejectedBeforeAnyOutputOrKeyRead(t *testing.T) {
	s := strings.Replace(basic, "type: process_kill, target: app", "type: resource_limit, target: app, params: {memory: 128m}", 1)
	if _, e := Compile(parse(t, s), t.TempDir(), ""); e == nil || !strings.Contains(e.Error(), "unsupported") {
		t.Fatal(e)
	}
}
func TestGraphUsesSameRootAdmissionAndTargetRules(t *testing.T) {
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Load("../../test/multiservice/scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	policy := filepath.Join(root, "test/multiservice/runtime-policy.json")
	p, e := Compile(s, root, policy)
	if e != nil || p.Graph == nil || !p.Runnable {
		t.Fatal(p, e)
	}
	s.Checks[0].Target = "outside"
	if _, e = Compile(s, root, policy); e == nil {
		t.Fatal("missing check admitted")
	}
	s.Checks[0].Target = "db"
	if _, e = Compile(s, root, policy); e != nil {
		t.Fatal(e)
	}
}
func TestRejectUnknownPolicyAndNoGenericDataFallback(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "policy.json")
	os.WriteFile(p, []byte(`{"unknown":true}`), 0600)
	if _, e := LoadPolicy(p); e == nil {
		t.Fatal("unknown policy accepted")
	}
	s := parse(t, basic)
	s.App.Data = &scenario.Data{}
	if _, e := Compile(s, d, ""); e == nil {
		t.Fatal("data silently ignored")
	}
}

func TestDependencyScenarioAndAgentScopeAdmission(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load("../../test/multiservice/dependency-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	policy := filepath.Join(root, "test/multiservice/runtime-policy.json")
	if p, e := Compile(s, root, policy); e != nil || !p.Runnable {
		t.Fatal(p, e)
	}
	s.Agent.AllowedServices = append(s.Agent.AllowedServices, "production")
	if _, e := Compile(s, root, policy); e == nil {
		t.Fatal("nonexistent scope admitted")
	}
}

func TestNetworkIsolationAdmissionIsGraphDependencyOnly(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load("../../test/multiservice/network-isolation-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	policy := filepath.Join(root, "test/multiservice/runtime-policy.json")
	if p, e := Compile(s, root, policy); e != nil || !p.Runnable {
		t.Fatal(p, e)
	}
	s.Faults[0].Target = "api"
	if _, e = Compile(s, root, policy); e == nil {
		t.Fatal("primary isolation admitted")
	}
	single := parse(t, strings.Replace(basic, "process_kill", "network_isolation", 1))
	if _, e = Compile(single, root, ""); e == nil {
		t.Fatal("single isolation admitted")
	}
}

func TestRestartProbeDeclaredTargetAdmission(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load("../../test/multiservice/native-port-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	s.RestartProbe = []string{"outside"}
	if _, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil {
		t.Fatal("unknown restart target")
	}
}

func TestCPUQuotaAdmissionReductionOnly(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load("../../test/multiservice/cpu-quota-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	policy := filepath.Join(root, "test/multiservice/runtime-policy.json")
	if _, e = Compile(s, root, policy); e != nil {
		t.Fatal(e)
	}
	s.Faults[0].Params["cpu"] = "1"
	if _, e = Compile(s, root, policy); e == nil {
		t.Fatal("nonreduction admitted")
	}
	s.Faults[0].Params["cpu"] = "0.05"
	s.Faults[0].Target = "api"
	if _, e = Compile(s, root, policy); e == nil {
		t.Fatal("primary CPU fault admitted")
	}
}

func TestDeclaredFileConfigAdmissionNoFallback(t *testing.T) {
	root, _ := filepath.Abs("../..")
	load := func() *scenario.Scenario {
		s, e := scenario.Load(filepath.Join(root, "test/multiservice/file-config-scenario.yaml"))
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := load()
	p, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
	if e != nil || p.Config == nil || len(p.Config.SHA256) != 64 {
		t.Fatal(p, e)
	}
	for _, change := range []func(*scenario.Scenario){func(s *scenario.Scenario) { s.Faults[0].Params["file"] = "host.json" }, func(s *scenario.Scenario) { s.Faults[0].Params["value"] = "ok" }, func(s *scenario.Scenario) { s.Agent.ServiceConfigKeys["db"] = []string{"UNDECLARED"} }, func(s *scenario.Scenario) { s.App.Config.Volume = "records" }, func(s *scenario.Scenario) { s.Faults[0].Params["value"] = "$secret" }} {
		s = load()
		change(s)
		if _, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil {
			t.Fatal("bad config admitted")
		}
	}
}

func TestAcknowledgedWorkAdmissionRequiresExplicitSeedPolicy(t *testing.T) {
	root, _ := filepath.Abs("../..")
	load := func() *scenario.Scenario {
		s, e := scenario.Load(filepath.Join(root, "test/multiservice/ack-work-scenario.yaml"))
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := load()
	p, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
	if e != nil || p.Acknowledged == nil || p.Acknowledged.Rows != 2 {
		t.Fatal(p, e)
	}
	s.App.Data.Seed.VerificationPolicy = "exact"
	if _, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil {
		t.Fatal("exact policy admitted write")
	}
	s = load()
	s.App.Data.Acknowledged.Path = "https://external.invalid/write"
	if _, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil {
		t.Fatal("external write admitted")
	}
}

func TestJSONIncidentUsesSameEffectFreeAdmission(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load(filepath.Join(root, "test/multiservice/json-incident-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	p, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
	if e != nil || !p.Runnable || p.Config == nil || p.Acknowledged == nil {
		t.Fatal(p, e)
	}
	s.Agent.ServiceConfigKeys = nil
	if _, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil {
		t.Fatal("implicit repair scope")
	}
}

func TestDiagnosisAdmissionDoesNotExposeHiddenTruth(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load(filepath.Join(root, "test/multiservice/diagnosis-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	p, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), s.Diagnosis.Cause) {
		t.Fatal("truth exposed")
	}
	s.Diagnosis.Component = "absent"
	if _, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil {
		t.Fatal("unknown expected component")
	}
}

func TestMissingConfigKeyDoesNotGrantArbitraryDeletion(t *testing.T) {
	root, _ := filepath.Abs("../..")
	load := func() *scenario.Scenario {
		s, e := scenario.Load(filepath.Join(root, "test/multiservice/missing-config-scenario.yaml"))
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := load()
	if p, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e != nil || !p.Runnable {
		t.Fatal(p, e)
	}
	for _, change := range []func(*scenario.Scenario){func(s *scenario.Scenario) { s.Faults[0].Target = "api" }, func(s *scenario.Scenario) { s.Faults[0].Params["key"] = "UNDECLARED" }, func(s *scenario.Scenario) { s.Faults[0].Params["file"] = "host.json" }} {
		s = load()
		change(s)
		if _, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil {
			t.Fatal("arbitrary deletion admitted")
		}
	}
}

func sourceBindingScenario(t *testing.T, mode string) (*scenario.Scenario, string) {
	t.Helper()
	root := t.TempDir()
	appDir := filepath.Join(root, "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Dockerfile", "app.py"} {
		if err := os.WriteFile(filepath.Join(appDir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	faults := ""
	if mode != "baseline" {
		faults = "faults: [{id: stop, type: process_kill, target: app}]\n"
	}
	s := parse(t, `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: baseline-source-binding}
mode: `+mode+`
app:
  build: {context: app, port: 8080}
  health: {path: /}
  source: {inputs: [Dockerfile, app.py], editable: [app.py]}
`+faults+`checks: [{id: health, type: http, path: /}]
limits: {setup: 1m, grade: 1s}
`)
	return s, root
}

func TestBaselineWithDeclaredSourceInputsAdmitted(t *testing.T) {
	s, root := sourceBindingScenario(t, "baseline")
	p, err := Compile(s, root, "")
	if err != nil {
		t.Fatalf("baseline carrying declared source inputs for digest binding must be admitted: %v", err)
	}
	if p.Source == nil || p.Source.SHA256 == "" {
		t.Fatal("baseline binds declared inputs through a prepared pristine snapshot plan (the agentless backend builds from it)")
	}
}

func TestNonAgentlessModesWithDeclaredSourceStillRejected(t *testing.T) {
	s, root := sourceBindingScenario(t, "resilience")
	if _, err := Compile(s, root, ""); err == nil || !strings.Contains(err.Error(), "source repair requires explicit single build") {
		t.Fatalf("resilience with declared source inputs must stay rejected, got %v", err)
	}
}
