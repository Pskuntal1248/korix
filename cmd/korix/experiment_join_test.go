package main

// Joined chain test: repository inference -> derived candidates -> operator
// confirmed ExperimentProfile -> onboarding.Compile WITH a scored
// measured-profile policy (probe stubbed at the admission test seam) ->
// shared runner.Run against a simulated backend -> independent
// manifestation, preservation and recovery results.
//
// Explicit limits of this evidence: the backend is simulated (no Docker);
// only two mapped single-app recipes are emittable; derived GET routes are
// confirmed candidates, not independently proven business checks; agent
// runtime/entrypoint are operator decisions, not inference.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// joinBackend is a simulated backend (NOT Docker): a real local HTTP app
// whose /other route a "fault" breaks, so check and lifecycle code run
// against real HTTP.
type joinBackend struct {
	otherBroken atomic.Bool
	srv         *httptest.Server
	injected    []string
}

func newJoinBackend() *joinBackend {
	f := &joinBackend{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" && f.otherBroken.Load() {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(200)
	}))
	return f
}

func (f *joinBackend) Setup(context.Context, *scenario.Scenario) error       { return nil }
func (f *joinBackend) WaitHealthy(context.Context, *scenario.Scenario) error { return nil }
func (f *joinBackend) Inject(_ context.Context, fl scenario.Fault) (runner.Injection, error) {
	f.injected = append(f.injected, fl.ID)
	f.otherBroken.Store(true)
	return runner.Injection{FaultID: fl.ID, Applied: true, Evidence: "simulated: broke /other"}, nil
}
func (f *joinBackend) CheckEnv() *checks.Env {
	return &checks.Env{BaseURL: f.srv.URL, Poll: 5 * time.Millisecond}
}
func (f *joinBackend) Teardown(context.Context) error { f.srv.Close(); return nil }

type fnAgent func(context.Context) error

func (a fnAgent) Run(ctx context.Context) error { return a(ctx) }

const joinFlaskApp = `from flask import Flask
app = Flask(__name__)

@app.route("/")
def index():
    return "ok"

@app.route("/other")
def other():
    return "other"

@app.route("/login", methods=["GET", "POST"])
def login():
    return "login"
`

func TestExperimentChainJoinsInferenceThroughRunner(t *testing.T) {
	root := t.TempDir()
	for p, b := range map[string]string{"app.py": joinFlaskApp, "requirements.txt": "flask\n", "agent/agent.py": "# agent entrypoint\n", "Dockerfile": "FROM python:3.12\nCMD python app.py\n"} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, c, err := repoinfer.DeriveCandidates(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	prof, err := p.ExperimentProfile(c, repoinfer.ExperimentAnswers{
		Context: ".", Name: "join-exp", Port: 8080, ReadinessPath: "/", Editable: []string{"app.py"},
		BusinessPath: "/other", PreservePaths: []string{"/"}, IncidentID: "service-process-crash",
		AgentRuntime: "command", Entrypoint: "python /agent/agent.py", AgentBuild: "agent",
	})
	if err != nil {
		t.Fatalf("confirmed candidates must emit a profile: %v", err)
	}

	// Measured-profile/scored admission path: bind a profile to THIS
	// scenario's digests with a stubbed host probe.
	sc, err := onboarding.Compile(prof, root, "")
	if err != nil {
		t.Fatalf("profile must satisfy onboarding.Compile: %v", err)
	}
	appSHA, err := scenario.AppDigest(sc.Scenario.App)
	if err != nil {
		t.Fatal(err)
	}
	wSHA, err := scenario.WorkloadDigest(sc.Scenario.Workload)
	if err != nil {
		t.Fatal(err)
	}
	inSHA, err := scenario.InputsDigest(root, sc.Scenario.App.Source.Inputs)
	if err != nil {
		t.Fatal(err)
	}
	host := capacity.HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, MemTotalMiB: 8192, DesktopVM: false, DockerDaemon: true, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"}
	measure := capacity.Profile{
		APIVersion: capacity.Version, ID: "join", MeasuredEvidence: "test host, run artifact t",
		MeasuredAt: time.Now().UTC().Format(time.RFC3339), AppSHA256: appSHA, WorkloadSHA256: wSHA, InputsSHA256: inSHA,
		Host:               host,
		Services:           []capacity.ServiceMeasure{{ID: "app", IdleWorkingSetMiB: 10, LoadWorkingSetMiB: 20, PeakWorkingSetMiB: 30, CPUP95: 10}},
		AgentWorkingSetMiB: 100, BuildPeakMiB: 200, ImageMiB: 50,
	}
	dir := t.TempDir()
	mb, _ := json.Marshal(measure)
	if err := os.WriteFile(filepath.Join(dir, "profile.json"), mb, 0o600); err != nil {
		t.Fatal(err)
	}
	pol := application.Policy{
		PerService:        application.Resources{MemoryMiB: 1024, CPU: 2, PIDs: 256, TmpfsMiB: 128},
		Total:             application.Resources{MemoryMiB: 2048, CPU: 4, PIDs: 512, TmpfsMiB: 256},
		Defaults:          application.Resources{MemoryMiB: 256, CPU: 1, PIDs: 128, TmpfsMiB: 64},
		TrustedLocalBuild: true,
		Scored:            &application.ScoredPolicy{MeasuredProfile: "profile.json", Headroom: 2, ExclusiveExperiment: true, MaxProfileAgeHours: 24},
	}
	pb, _ := json.Marshal(pol)
	pp := filepath.Join(dir, "policy.json")
	if err := os.WriteFile(pp, pb, 0o600); err != nil {
		t.Fatal(err)
	}
	old := admission.ProbeHost
	admission.ProbeHost = func() capacity.Host {
		return capacity.Host{Docker: &capacity.Docker{MemoryMiB: 8192, InUseMiB: 0, DataRootFreeMiB: 40960, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"}}
	}
	defer func() { admission.ProbeHost = old }()

	compiled, err := onboarding.Compile(prof, root, pp)
	if err != nil {
		t.Fatalf("scored admission must admit the bound fresh fit: %v", err)
	}
	if !compiled.Admission.Runnable || compiled.Admission.Scored == nil || compiled.Admission.Scored.AppMiB == 0 {
		t.Fatalf("measured caps must attach: %+v", compiled.Admission.Scored)
	}

	resolved, recipe, err := compiled.Scenario.ResolveIncident()
	if err != nil {
		t.Fatalf("incident binding must resolve: %v", err)
	}
	if recipe == nil || recipe.ID != "service-process-crash" || len(resolved.Faults) != 1 {
		t.Fatalf("expected the confirmed recipe to resolve to one fault: %+v", resolved.Faults)
	}
	f := newJoinBackend()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.jsonl"), "r")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	res, err := runner.Run(context.Background(), resolved, f, fnAgent(func(context.Context) error {
		f.otherBroken.Store(false) // the "agent" repairs the app
		return nil
	}), l)
	if err != nil || !res.Passed || !res.Scored {
		t.Fatalf("run must pass after repair: res=%+v err=%v", res, err)
	}
	if !res.Baseline.Passed {
		t.Fatal("baseline business check must pass before the fault")
	}
}
