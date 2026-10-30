package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// fakeBackend stands in for Docker: it proves the CLI wiring, exit codes and
// result files, not Docker behavior.
type fakeBackend struct {
	srv        *httptest.Server
	healthy    atomic.Bool
	breaks     bool
	setupErr   error
	tornDown   atomic.Bool
	teardownE  error
	sourcePlan *sourcerepair.Plan
}

func (f *fakeBackend) ConfigureSource(p sourcerepair.Plan, _ string, _ func(sourcerepair.Event) error) error {
	f.sourcePlan = &p
	return nil
}

func (f *fakeBackend) Setup(context.Context, *scenario.Scenario) error { return f.setupErr }
func (f *fakeBackend) WaitHealthy(context.Context, *scenario.Scenario) error {
	return nil
}
func (f *fakeBackend) Inject(_ context.Context, fl scenario.Fault) (runner.Injection, error) {
	if f.breaks {
		f.healthy.Store(false)
	}
	return runner.Injection{FaultID: fl.ID, Applied: true, Evidence: "fake injection"}, nil
}
func (f *fakeBackend) CheckEnv() *checks.Env {
	return &checks.Env{BaseURL: f.srv.URL, Poll: 5 * time.Millisecond}
}
func (f *fakeBackend) Teardown(context.Context) error {
	f.tornDown.Store(true)
	f.srv.Close()
	return f.teardownE
}

func useFake(t *testing.T, f *fakeBackend) {
	t.Helper()
	f.healthy.Store(true)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !f.healthy.Load() {
			w.WriteHeader(500)
		}
	}))
	old := newBackend
	newBackend = func(string, string) runner.Backend { return f }
	t.Cleanup(func() { newBackend = old })
}

const resilienceYAML = `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: res-test}
mode: resilience
app: {image: img, port: 80, health: {path: /}}
faults:
  - {id: kill, type: process_kill, target: app, params: {mode: crash}}
checks:
  - {id: up, type: http, path: /}
limits: {setup: 2s, manifest: 1s, grade: 1s, teardown: 2s}
`

func writeScenario(t *testing.T) (string, string) {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "s.yaml")
	if err := os.WriteFile(p, []byte(resilienceYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	return p, filepath.Join(d, "out")
}

func TestRunResiliencePassWritesResultAndLedger(t *testing.T) {
	f := &fakeBackend{}
	useFake(t, f)
	p, out := writeScenario(t)
	c, stdout, stderr := do("run", "--out", out, p)
	if c != 0 || !strings.Contains(stdout, "PASSED") {
		t.Fatalf("code=%d out=%q err=%q", c, stdout, stderr)
	}
	if !f.tornDown.Load() {
		t.Fatal("teardown must run")
	}
	b, err := os.ReadFile(filepath.Join(out, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r runner.Result
	if err := json.Unmarshal(b, &r); err != nil || !r.Passed || !r.Scored {
		t.Fatalf("result=%+v err=%v", r, err)
	}
	if _, err := os.Stat(filepath.Join(out, "ledger.jsonl")); err != nil {
		t.Fatal(err)
	}
}

func TestRunResilienceFailureIsExit1AndEnvironmentIsExit3(t *testing.T) {
	f := &fakeBackend{breaks: true}
	useFake(t, f)
	p, out := writeScenario(t)
	if c, stdout, _ := do("run", "--out", out, p); c != 1 || !strings.Contains(stdout, "FAILED") {
		t.Fatalf("code=%d out=%q", c, stdout)
	}

	g := &fakeBackend{setupErr: os.ErrPermission}
	useFake(t, g)
	_, out2 := writeScenario(t)
	if c, stdout, _ := do("run", "--out", out2, p); c != 3 || !strings.Contains(stdout, "NOT SCORED") {
		t.Fatalf("code=%d out=%q", c, stdout)
	}
	if !g.tornDown.Load() {
		t.Fatal("teardown must run after a setup failure")
	}
}

func TestRunUsageAndCleanupFailureIsReported(t *testing.T) {
	if c, _, _ := do("run"); c != 2 {
		t.Fatal("usage")
	}
	f := &fakeBackend{teardownE: os.ErrClosed}
	useFake(t, f)
	p, out := writeScenario(t)
	c, stdout, _ := do("run", "--out", out, p)
	if c != 3 || !strings.Contains(stdout, "cleanup error") {
		t.Fatalf("code=%d out=%q", c, stdout)
	}
}

func TestDurableAckJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ack.jsonl")
	for _, state := range []string{"intent", "acknowledged"} {
		if e := appendAckEvidence(path, ackwork.Event{Sequence: 1, State: state, RequestSHA256: "digest"}); e != nil {
			t.Fatal(e)
		}
	}
	raw, e := os.ReadFile(path)
	if e != nil || len(strings.Split(strings.TrimSpace(string(raw)), "\n")) != 2 {
		t.Fatal(string(raw), e)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
}

func TestRunBaselineWithDeclaredSourceConfiguresSnapshotPlan(t *testing.T) {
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
	f := &fakeBackend{}
	useFake(t, f)
	sc, err := scenario.Parse(strings.NewReader(`apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: baseline-src}
mode: baseline
app:
  build: {context: app, port: 8080}
  health: {path: /}
  source: {inputs: [Dockerfile, app.py], editable: [app.py]}
checks: [{id: health, type: http, path: /}]
limits: {setup: 1m, grade: 1s}
`))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	rc := runPreparedScenario(context.Background(), sc, root, "", "", filepath.Join(root, "out"), &out, &out, "", func(ledger.Record) error { return nil }, "")
	if rc != 0 {
		t.Fatalf("agentless baseline with declared inputs must run through the shared engine, got %d (%s)", rc, out.String())
	}
	if f.sourcePlan == nil {
		t.Fatal("run must configure the prepared snapshot plan on an agentless backend")
	}
}
