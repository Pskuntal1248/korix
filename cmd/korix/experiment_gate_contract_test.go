package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// emittedFlaskrProfile builds the Flaskr gate profile through the
// repo-to-experiment emit path instead of the hand-authored profile.yaml.
// Setup and candidates are derived from test/flaskr-model/app; the authored
// oracle command and agent task are operator inputs taken from the reviewed
// fixture file (they are authored experiment design, never derived). The
// emitted profile exercises the source-behavior-regression recipe: a
// declared replacement of the editable source (flaskr/blog.py ->
// fixtures/broken-blog.py) breaks the business operation, and the run
// proves the model agent's source-repair capability against the hidden
// independent oracle plus unrelated preservation checks.
func emittedFlaskrProfile(t *testing.T, root string) onboarding.Profile {
	t.Helper()
	hand, e := onboarding.Load(filepath.Join(root, "profile.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	var oracle, task string
	for _, ch := range hand.Checks {
		if ch.Type == scenario.CheckCommand {
			oracle = ch.Run
		}
	}
	if hand.Agent != nil {
		task = hand.Agent.Task
	}
	p, c, e := repoinfer.DeriveCandidates(context.Background(), filepath.Join(root, "app"))
	if e != nil {
		t.Fatal(e)
	}
	prof, e := p.ExperimentProfile(c, repoinfer.ExperimentAnswers{
		Context: "app", Name: hand.Name, Port: 8080, ReadinessPath: "/",
		Editable:     []string{"flaskr/blog.py"},
		BusinessPath: "/", BusinessCheckID: "ordering-data", BusinessCommand: oracle,
		PreservePaths: []string{"/hello", "/auth/login"}, PreserveCheckIDs: []string{"hello", "login"},
		PreserveBodies: []string{"Hello, World!", "Log In"},
		WritablePaths:  append([]string(nil), hand.Single.WritablePaths...),
		IncidentID:     "source-behavior-regression", IncidentKey: "flaskr/blog.py", IncidentValue: "fixtures/broken-blog.py",
		AgentRuntime: "command", Entrypoint: "python /agent/agent.py", AgentBuild: "agent",
		AgentTask: task, AgentMaxSteps: 40,
		LimitSetup: "4m", LimitAgent: "4m", LimitManifest: "30s", LimitGrade: "30s", LimitTeardown: "1m",
	})
	if e != nil {
		t.Fatalf("emitted experiment profile: %v", e)
	}
	return prof
}

// The emitted profile must reproduce the reviewed fixture's full experiment
// semantics: same incident payload, same hidden oracle and preservation
// checks, same agent contract and budgets. This retains the actual
// model-repair goal through the emit path instead of substituting a
// different process/config scenario.
func TestEmittedExperimentMatchesFlaskrFixture(t *testing.T) {
	root := filepath.Join("..", "..", "test", "flaskr-model")
	hand, e := onboarding.Load(filepath.Join(root, "profile.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	prof := emittedFlaskrProfile(t, root)
	if !reflect.DeepEqual(prof.Incident, hand.Incident) {
		t.Fatalf("incident differs:\nemitted %+v\nfixture %+v", prof.Incident, hand.Incident)
	}
	if !reflect.DeepEqual(prof.Checks, hand.Checks) {
		t.Fatalf("checks differ:\nemitted %+v\nfixture %+v", prof.Checks, hand.Checks)
	}
	if !reflect.DeepEqual(prof.Preserve, hand.Preserve) {
		t.Fatalf("preserve differs:\nemitted %+v\nfixture %+v", prof.Preserve, hand.Preserve)
	}
	if !reflect.DeepEqual(prof.Agent, hand.Agent) {
		t.Fatalf("agent differs:\nemitted %+v\nfixture %+v", prof.Agent, hand.Agent)
	}
	if !reflect.DeepEqual(prof.Limits, hand.Limits) {
		t.Fatalf("limits differ:\nemitted %+v\nfixture %+v", prof.Limits, hand.Limits)
	}
	if !reflect.DeepEqual(prof.Single, hand.Single) {
		t.Fatalf("app setup differs:\nemitted %+v\nfixture %+v", prof.Single, hand.Single)
	}
}

// gateAPI builds the real local API server wired like the live gate, with
// the operator project config carrying the given runtime policy file.
func gateAPI(t *testing.T, root, policyPath string) (*localapi.Server, func(string, string, any) *httptest.ResponseRecorder) {
	t.Helper()
	history := filepath.Join(t.TempDir(), "history.json")
	st, e := runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { st.Close() })
	svc, e := execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "local-test-only", Execute: map[string]execution.Execute{}}
	if e := configureOnboarding(api, []serverProject{{ID: "flaskr", Project: root, Policy: policyPath}}, history); e != nil {
		t.Fatal(e)
	}
	request := func(method, path string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer local-test-only")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	return api, request
}

func gatePolicy(t *testing.T, dir, measured string) string {
	t.Helper()
	pol := application.Policy{
		PerService:        application.Resources{MemoryMiB: 1024, CPU: 2, PIDs: 256, TmpfsMiB: 128},
		Total:             application.Resources{MemoryMiB: 2048, CPU: 4, PIDs: 512, TmpfsMiB: 256},
		Defaults:          application.Resources{MemoryMiB: 256, CPU: 1, PIDs: 128, TmpfsMiB: 64},
		TrustedLocalBuild: true,
		Scored:            &application.ScoredPolicy{MeasuredProfile: measured, Headroom: 2, ExclusiveExperiment: true, MaxProfileAgeHours: 24},
	}
	pb, _ := json.Marshal(pol)
	pp := filepath.Join(dir, "policy.json")
	if e := os.WriteFile(pp, pb, 0o600); e != nil {
		t.Fatal(e)
	}
	return pp
}

// Fail-closed gate wiring: the emitted experiment profile posted through
// the real API path must be refused while the measured-policy artifact from
// the execution machine is absent. Nothing unmeasured may run.
func TestGateRefusesEmittedProfileWithoutMeasuredArtifact(t *testing.T) {
	root, e := filepath.Abs(filepath.Join("..", "..", "test", "flaskr-model"))
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	_, request := gateAPI(t, root, gatePolicy(t, dir, "missing-measured-profile.json"))
	prof := emittedFlaskrProfile(t, root)
	pb, e := yaml.Marshal(prof)
	if e != nil {
		t.Fatal(e)
	}
	w := request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: "flaskr", ProfileYAML: string(pb)})
	if w.Code == 201 {
		t.Fatal("gate admitted an experiment with no measured-policy artifact; scored admission must fail closed")
	}
}

// Wiring proof only: with a SYNTHETIC measured profile bound to this
// scenario's digests and a stubbed host probe, the emitted profile passes
// scored admission through the real API path and measured caps attach. The
// synthetic profile is not measured evidence; the real artifact is produced
// by korix bootstrap on the selected execution machine.
func TestGateAdmitsEmittedProfileWithSyntheticMeasuredBinding(t *testing.T) {
	root, e := filepath.Abs(filepath.Join("..", "..", "test", "flaskr-model"))
	if e != nil {
		t.Fatal(e)
	}
	prof := emittedFlaskrProfile(t, root)
	sc, e := onboarding.Compile(prof, root, "")
	if e != nil {
		t.Fatal(e)
	}
	appSHA, e := scenario.AppDigest(sc.Scenario.App)
	if e != nil {
		t.Fatal(e)
	}
	wSHA, e := scenario.WorkloadDigest(sc.Scenario.Workload)
	if e != nil {
		t.Fatal(e)
	}
	inputRoot := root
	if sc.Scenario.App.Build != nil {
		inputRoot = filepath.Join(root, sc.Scenario.App.Build.Context)
	}
	inSHA, e := scenario.InputsDigest(inputRoot, sc.Scenario.App.Source.Inputs)
	if e != nil {
		t.Fatal(e)
	}
	host := capacity.HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, MemTotalMiB: 8192, DesktopVM: false, DockerDaemon: true, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"}
	measure := capacity.Profile{
		APIVersion: capacity.Version, ID: "gate-synthetic", MeasuredEvidence: "synthetic test binding, not measured evidence",
		MeasuredAt: time.Now().UTC().Format(time.RFC3339), AppSHA256: appSHA, WorkloadSHA256: wSHA, InputsSHA256: inSHA,
		Host:               host,
		Services:           []capacity.ServiceMeasure{{ID: "app", IdleWorkingSetMiB: 10, LoadWorkingSetMiB: 20, PeakWorkingSetMiB: 30, CPUP95: 10}},
		AgentWorkingSetMiB: 100, BuildPeakMiB: 200, ImageMiB: 50,
	}
	dir := t.TempDir()
	mb, _ := json.Marshal(measure)
	if e := os.WriteFile(filepath.Join(dir, "profile.json"), mb, 0o600); e != nil {
		t.Fatal(e)
	}
	old := admission.ProbeHost
	admission.ProbeHost = func() capacity.Host {
		return capacity.Host{Docker: &capacity.Docker{MemoryMiB: 8192, InUseMiB: 0, DataRootFreeMiB: 40960, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"}}
	}
	defer func() { admission.ProbeHost = old }()
	_, request := gateAPI(t, root, gatePolicy(t, dir, "profile.json"))
	pb, e := yaml.Marshal(prof)
	if e != nil {
		t.Fatal(e)
	}
	w := request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: "flaskr", ProfileYAML: string(pb)})
	if w.Code != 201 {
		t.Fatalf("emitted profile with a bound measured artifact must pass the gate: %d %s", w.Code, w.Body.String())
	}
}

// Pipeline readiness: the scored gate digests the compiled experiment
// profile, so a bootstrap measurement of the same profile must produce
// identical app, workload and source-input digests, or the intended
// pipeline could never admit. This binds the measurement path to the gate
// path by construction (no Docker here; the real measurement still runs on
// the selected execution machine).
func TestMeasurementBindsTheEmittedExperimentDigests(t *testing.T) {
	root, e := filepath.Abs(filepath.Join("..", "..", "test", "flaskr-model"))
	if e != nil {
		t.Fatal(e)
	}
	prof := emittedFlaskrProfile(t, root)
	sc, e := onboarding.Compile(prof, root, "")
	if e != nil {
		t.Fatal(e)
	}
	gApp, e := scenario.AppDigest(sc.Scenario.App)
	if e != nil {
		t.Fatal(e)
	}
	gW, e := scenario.WorkloadDigest(sc.Scenario.Workload)
	if e != nil {
		t.Fatal(e)
	}
	inputRoot := root
	if sc.Scenario.App.Source != nil && sc.Scenario.App.Build != nil {
		inputRoot = filepath.Join(root, sc.Scenario.App.Build.Context)
	}
	var inputs []string
	if sc.Scenario.App.Source != nil {
		inputs = sc.Scenario.App.Source.Inputs
	}
	gIn, e := scenario.InputsDigest(inputRoot, inputs)
	if e != nil {
		t.Fatal(e)
	}
	m, bApp, bW, bIn, e := experimentMeasurementScenario(prof, root, "gate-compat")
	if e != nil {
		t.Fatal(e)
	}
	if m.Workload == nil || m.Incident != nil || m.Agent != nil {
		t.Fatal("measurement scenario must carry the declared load window and no incident/agent")
	}
	if gApp != bApp || gW != bW || gIn != bIn {
		t.Fatalf("measurement does not bind the gate digests:\napp %s vs %s\nworkload %s vs %s\ninputs %s vs %s", gApp, bApp, gW, bW, gIn, bIn)
	}
}
