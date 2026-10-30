package runner

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// fakeBackend is a test double, NOT a Docker backend. It serves a real local
// HTTP app whose health a "fault" toggles, so the check and lifecycle code run
// against real HTTP, but no container or fault is real.
type fakeBackend struct {
	healthy     atomic.Bool
	srv         *httptest.Server
	setupErr    error
	waitErr     error
	injectErr   error
	teardownErr error
	torndown    atomic.Int32
	injected    []string
	breakOnInj  bool
	otherBroken atomic.Bool // fault that breaks only /other
	breakOther  bool
	noop        bool // injector reports it could not apply the fault
	setupBlocks bool
	execFn      func(context.Context, string) (int, string, error)
}

func newFake() *fakeBackend {
	f := &fakeBackend{breakOnInj: true}
	f.healthy.Store(true)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" && f.otherBroken.Load() {
			w.WriteHeader(500)
			return
		}
		if !f.healthy.Load() {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(200)
	}))
	return f
}

func (f *fakeBackend) Setup(ctx context.Context, _ *scenario.Scenario) error {
	if f.setupBlocks {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.setupErr
}
func (f *fakeBackend) WaitHealthy(context.Context, *scenario.Scenario) error { return f.waitErr }
func (f *fakeBackend) Inject(_ context.Context, fl scenario.Fault) (Injection, error) {
	if f.injectErr != nil {
		return Injection{}, f.injectErr
	}
	if f.noop {
		return Injection{Applied: false, Evidence: "rule not found after apply"}, nil
	}
	f.injected = append(f.injected, fl.ID)
	if f.breakOther {
		f.otherBroken.Store(true)
	}
	if f.breakOnInj {
		f.healthy.Store(false)
	}
	return Injection{Applied: true, Evidence: "fake: marked applied"}, nil
}
func (f *fakeBackend) CheckEnv() *checks.Env {
	return &checks.Env{BaseURL: f.srv.URL, Poll: 5 * time.Millisecond, Exec: f.execFn}
}
func (f *fakeBackend) Teardown(context.Context) error {
	f.torndown.Add(1)
	f.srv.Close()
	return f.teardownErr
}

type fnAgent func(context.Context) error

func (a fnAgent) Run(ctx context.Context) error { return a(ctx) }

const y = `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: t}
mode: custom_fault
app:
  build: {context: ., port: 80}
  health: {path: /}
faults:
  - {id: f1, type: process_kill, target: app, params: {mode: crash}}
agent: {runtime: python, entrypoint: a.py, tools: [shell, submit]}
checks:
  - {id: up, type: http, path: /}
limits: {setup: 2s, agent: 2s, grade: 2s, teardown: 2s}
`

func scen(t *testing.T, text string) *scenario.Scenario {
	t.Helper()
	s, err := scenario.Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func led(t *testing.T) (*ledger.Ledger, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "l.jsonl")
	l, err := ledger.Open(p, "r")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, p
}

func phases(t *testing.T, p string) []string {
	recs, err := ledger.Read(p)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range recs {
		if r.Event == "start" {
			out = append(out, r.Phase)
		}
	}
	return out
}

func TestAgentFixesApp(t *testing.T) {
	f := newFake()
	l, p := led(t)
	res, err := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error {
		f.healthy.Store(true) // the "agent" repairs the app
		return nil
	}), l)
	if err != nil || !res.Passed || !res.Scored {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !res.Baseline.Passed {
		t.Fatal("baseline should have passed before the fault")
	}
	if f.torndown.Load() != 1 {
		t.Fatal("teardown must run exactly once")
	}
	got := strings.Join(phases(t, p), ",")
	if got != "setup,baseline,inject,manifest,fault-preservation,agent,grade,teardown" {
		t.Fatalf("phase order = %s", got)
	}
}

func TestAgentSaysDoneButAppStillBroken(t *testing.T) {
	f := newFake()
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { return nil }), l)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed || res.Class != failure.App || res.Reason != "checks_failed" || !res.Scored {
		t.Fatalf("a claimed fix must not pass if the app is still broken: %+v", res)
	}
}

func TestAgentErrorAndTimeout(t *testing.T) {
	f := newFake()
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { return errors.New("crash") }), l)
	if res.Class != failure.Agent || res.Reason != "agent_error" || err == nil {
		t.Fatalf("%+v %v", res, err)
	}

	f = newFake()
	l, _ = led(t)
	s := scen(t, strings.Replace(y, "agent: 2s", "agent: 50ms", 1))
	res, _ = Run(context.Background(), s, f, fnAgent(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }), l)
	if res.Class != failure.Agent || res.Reason != "agent_timeout" || !res.Scored {
		t.Fatalf("%+v", res)
	}
	if f.torndown.Load() != 1 {
		t.Fatal("teardown must run after an agent timeout")
	}
}

func TestEnvironmentFailuresAreNotScored(t *testing.T) {
	cases := map[string]func(*fakeBackend){
		"setup_failed":          func(f *fakeBackend) { f.setupErr = errors.New("docker down") },
		"app_never_healthy":     func(f *fakeBackend) { f.waitErr = errors.New("nope") },
		"inject_failed":         func(f *fakeBackend) { f.injectErr = errors.New("no") },
		"baseline_check_failed": func(f *fakeBackend) { f.healthy.Store(false) },
	}
	for want, mod := range cases {
		t.Run(want, func(t *testing.T) {
			f := newFake()
			mod(f)
			l, _ := led(t)
			ran := false
			res, err := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { ran = true; return nil }), l)
			if err == nil || res.Class != failure.Environment || res.Reason != want || res.Scored {
				t.Fatalf("res=%+v err=%v", res, err)
			}
			if ran {
				t.Fatal("agent must not run after an environment failure")
			}
			if f.torndown.Load() != 1 {
				t.Fatal("teardown must still run")
			}
		})
	}
}

func TestFaultThatDoesNothingIsNotAnAgentPass(t *testing.T) {
	old := manifestPoll
	manifestPoll = 5 * time.Millisecond
	defer func() { manifestPoll = old }()
	f := newFake()
	f.breakOnInj = false // the fault has no effect on the app
	l, _ := led(t)
	ran := false
	s := scen(t, strings.Replace(y, "grade: 2s,", "grade: 2s, manifest: 100ms,", 1))
	res, err := Run(context.Background(), s, f, fnAgent(func(context.Context) error { ran = true; return nil }), l)
	if err == nil || res.Reason != "fault_not_manifested" || res.Class != failure.Environment || res.Scored {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if ran || res.Passed {
		t.Fatal("agent must not run and the run must not pass when the fault had no effect")
	}
	if f.torndown.Load() != 1 {
		t.Fatal("teardown must run")
	}
}

func TestSetupTimeout(t *testing.T) {
	f := newFake()
	f.setupBlocks = true
	l, _ := led(t)
	s := scen(t, strings.Replace(y, "setup: 2s", "setup: 50ms", 1))
	res, _ := Run(context.Background(), s, f, fnAgent(func(context.Context) error { return nil }), l)
	if res.Reason != "setup_timeout" || res.Class != failure.Environment {
		t.Fatalf("%+v", res)
	}
}

func TestCancelledRunIsEnvironmentAndCleansUp(t *testing.T) {
	f := newFake()
	l, _ := led(t)
	ctx, cancel := context.WithCancel(context.Background())
	res, _ := Run(ctx, scen(t, y), f, fnAgent(func(c context.Context) error {
		cancel()
		<-c.Done()
		return c.Err()
	}), l)
	if res.Class != failure.Environment || res.Reason != "run_cancelled" {
		t.Fatalf("%+v", res)
	}
	if f.torndown.Load() != 1 {
		t.Fatal("teardown must run after cancellation")
	}
}

func TestResilienceModeNoAgent(t *testing.T) {
	f := newFake()
	l, p := led(t)
	r := `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: r}
mode: resilience
app:
  build: {context: ., port: 80}
  health: {path: /}
faults:
  - {id: f1, type: process_kill, target: app, params: {mode: crash}}
checks:
  - {id: up, type: http, path: /}
limits: {setup: 2s, grade: 100ms, manifest: 100ms}
`
	res, err := Run(context.Background(), scen(t, r), f, nil, l)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed || res.Class != failure.App {
		t.Fatalf("app with no recovery must fail resilience: %+v", res)
	}
	if got := strings.Join(phases(t, p), ","); got != "setup,baseline,inject,manifest,fault-preservation,observe,grade,teardown" {
		t.Fatalf("phases = %s", got)
	}
	// Same, but the app recovers by itself.
	f2 := newFake()
	f2.breakOnInj = false
	l2, _ := led(t)
	res, err = Run(context.Background(), scen(t, r), f2, nil, l2)
	if err != nil || !res.Passed {
		t.Fatalf("self-healing app should pass: %+v %v", res, err)
	}
	if res.FaultManifested == nil || *res.FaultManifested {
		t.Fatal("an absorbed fault must be reported as FaultManifested=false")
	}
	if len(res.Injections) != 1 || !res.Injections[0].Applied {
		t.Fatalf("injection confirmation must be recorded: %+v", res.Injections)
	}
}

func TestResilienceNoOpInjectorIsInvalidNotResilient(t *testing.T) {
	f := newFake()
	f.noop = true
	l, _ := led(t)
	r := `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: r}
mode: resilience
app:
  build: {context: ., port: 80}
  health: {path: /}
faults:
  - {id: f1, type: process_kill, target: app, params: {mode: crash}}
checks:
  - {id: up, type: http, path: /}
limits: {setup: 2s, grade: 100ms, manifest: 100ms}
`
	res, err := Run(context.Background(), scen(t, r), f, nil, l)
	if err == nil || res.Passed || res.Scored || res.Reason != "injection_not_applied" || res.Class != failure.Environment {
		t.Fatalf("a no-op injector must not look like a resilient app: res=%+v err=%v", res, err)
	}
}

func TestAgentModeNoOpInjectorIsInvalid(t *testing.T) {
	f := newFake()
	f.noop = true
	l, _ := led(t)
	ran := false
	res, err := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { ran = true; return nil }), l)
	if err == nil || res.Reason != "injection_not_applied" || res.Scored || ran {
		t.Fatalf("res=%+v err=%v ran=%v", res, err, ran)
	}
}

func TestModeGuards(t *testing.T) {
	l, _ := led(t)
	if _, err := Run(context.Background(), scen(t, y), newFake(), nil, l); err == nil {
		t.Fatal("agent mode without agent must error")
	}
	inc := strings.Replace(y, "mode: custom_fault", "mode: incident_library", 1)
	inc = strings.Replace(inc, "faults:\n  - {id: f1, type: process_kill, target: app, params: {mode: crash}}\n", "incident: {id: some-incident}\n", 1)
	if _, err := Run(context.Background(), parseIncidentUnchecked(t, inc), newFake(), fnAgent(func(context.Context) error { return nil }), l); err == nil || !strings.Contains(err.Error(), "unknown incident") {
		t.Fatalf("incident mode must refuse to run: %v", err)
	}
	bad := strings.Replace(y, "mode: custom_fault", "mode: nope", 1)
	if _, err := Run(context.Background(), scen(t, bad), newFake(), nil, l); err == nil {
		t.Fatal("invalid scenario must not run")
	}
}

const yExpect = `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: t}
mode: custom_fault
app:
  build: {context: ., port: 80}
  health: {path: /}
faults:
  - {id: f1, type: process_kill, target: app, params: {mode: crash}, expect: [EXPECT]}
agent: {runtime: python, entrypoint: a.py, tools: [shell, submit]}
checks:
  - {id: up, type: http, path: /}
  - {id: other, type: http, path: /other}
limits: {setup: 2s, agent: 2s, grade: 2s, manifest: 150ms}
`

func TestExpectedSymptomMustMatch(t *testing.T) {
	old := manifestPoll
	manifestPoll = 5 * time.Millisecond
	defer func() { manifestPoll = old }()

	// The fault breaks only /other. Expecting "up" to fail must NOT be
	// satisfied by this unrelated failure.
	f := newFake()
	f.breakOnInj, f.breakOther = false, true
	l, _ := led(t)
	ran := false
	res, err := Run(context.Background(), scen(t, strings.Replace(yExpect, "EXPECT", "up", 1)), f, fnAgent(func(context.Context) error { ran = true; return nil }), l)
	if err == nil || res.Reason != "fault_not_manifested" || ran {
		t.Fatalf("wrong symptom must not satisfy the gate: res=%+v err=%v ran=%v", res, err, ran)
	}
	if !strings.Contains(err.Error(), "up") || !strings.Contains(err.Error(), "still passing") {
		t.Fatalf("error should name the expected check: %v", err)
	}

	// Expecting "other" is satisfied.
	f = newFake()
	f.breakOnInj, f.breakOther = false, true
	l, _ = led(t)
	res, err = Run(context.Background(), scen(t, strings.Replace(yExpect, "EXPECT", "other", 1)), f, fnAgent(func(context.Context) error {
		f.otherBroken.Store(false)
		return nil
	}), l)
	if err != nil || !res.Passed || res.FaultManifested == nil || !*res.FaultManifested {
		t.Fatalf("expected symptom should pass the gate: res=%+v err=%v", res, err)
	}
}

func TestSymptomShown(t *testing.T) {
	v := checks.Verdict{Results: []checks.Result{{ID: "a", Passed: true}, {ID: "b", Passed: false}}}
	if !symptomShown(v, nil) {
		t.Fatal("any failure counts when nothing is expected")
	}
	if symptomShown(v, []string{"a"}) || !symptomShown(v, []string{"b"}) || symptomShown(v, []string{"a", "b"}) {
		t.Fatal("every expected check must be failing")
	}
	if symptomShown(checks.Verdict{Passed: true, Results: []checks.Result{{ID: "a", Passed: true}}}, nil) {
		t.Fatal("no failure, no symptom")
	}
}

// A command check whose exec transport fails (docker down) is an environment
// failure, never an app or agent result. A command exiting non-zero still is.
const yCmd = `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: t}
mode: custom_fault
app:
  build: {context: ., port: 80}
  health: {path: /}
faults:
  - {id: f1, type: process_kill, target: app, params: {mode: crash}}
agent: {runtime: python, entrypoint: a.py, tools: [shell, submit]}
checks:
  - {id: up, type: http, path: /}
  - {id: cmd, type: command, run: "true"}
limits: {setup: 2s, agent: 2s, grade: 2s, teardown: 2s}
`

func TestInfraErrorAtBaselineIsEnvironment(t *testing.T) {
	f := newFake()
	f.execFn = func(context.Context, string) (int, string, error) {
		return 0, "", errors.New("docker infrastructure error")
	}
	l, _ := led(t)
	ran := false
	res, err := Run(context.Background(), scen(t, yCmd), f, fnAgent(func(context.Context) error { ran = true; return nil }), l)
	if err == nil || res.Class != failure.Environment || res.Reason != "check_infrastructure_error" || res.Scored || ran {
		t.Fatalf("res=%+v err=%v ran=%v", res, err, ran)
	}
}

func TestInfraErrorAtGradeIsNotScoredAsAppFailure(t *testing.T) {
	f := newFake()
	agentDone := false
	f.execFn = func(context.Context, string) (int, string, error) {
		if agentDone {
			return 0, "", errors.New("docker infrastructure error")
		}
		return 0, "", nil
	}
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, yCmd), f, fnAgent(func(context.Context) error {
		f.healthy.Store(true)
		agentDone = true
		return nil
	}), l)
	if err == nil || res.Scored || res.Passed || res.Class != failure.Environment || res.Reason != "check_infrastructure_error" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestCommandNonZeroExitIsStillAnAppResult(t *testing.T) {
	f := newFake()
	calls := 0
	f.execFn = func(context.Context, string) (int, string, error) {
		calls++
		if calls == 1 {
			return 0, "", nil // baseline passes
		}
		return 3, "still broken", nil
	}
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, yCmd), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
	if err != nil || !res.Scored || res.Passed || res.Reason != "checks_failed" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestTeardownFailureAfterPassIsUnscoredAndRecorded(t *testing.T) {
	f := newFake()
	f.teardownErr = errors.New("rm failed")
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error {
		f.healthy.Store(true)
		return nil
	}), l)
	if err == nil || res.Passed || res.Scored || res.CleanupError != "rm failed" || res.Reason != "teardown_failed" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestTeardownFailureKeepsEarlierFailure(t *testing.T) {
	f := newFake()
	f.setupErr = errors.New("docker down")
	f.teardownErr = errors.New("rm failed")
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { return nil }), l)
	if err == nil || res.Reason != "setup_failed" || res.CleanupError != "rm failed" || res.Scored {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !strings.Contains(err.Error(), "setup_failed") {
		t.Fatalf("original error masked: %v", err)
	}
}

// urlSwapBackend moves the app to a new address on Inject, as a recreated
// container with a new published port would.
type urlSwapBackend struct {
	*fakeBackend
	second *httptest.Server
	swap   atomic.Bool
}

func (u *urlSwapBackend) Inject(ctx context.Context, fl scenario.Fault) (Injection, error) {
	u.swap.Store(true)
	return Injection{FaultID: fl.ID, Applied: true, Evidence: "fake: recreated at new address"}, nil
}
func (u *urlSwapBackend) CheckEnv() *checks.Env {
	e := u.fakeBackend.CheckEnv()
	if u.swap.Load() {
		e.BaseURL = u.second.URL
	}
	return e
}

func TestChecksFollowRefreshedBaseURL(t *testing.T) {
	f := newFake()
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer broken.Close()
	u := &urlSwapBackend{fakeBackend: f, second: broken}
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, y), u, fnAgent(func(context.Context) error { return nil }), l)
	if err != nil && res == nil {
		t.Fatal(err)
	}
	if res.FaultManifested == nil || !*res.FaultManifested {
		t.Fatalf("checks must read the new address after inject: %+v err=%v", res, err)
	}
	if res.Baseline == nil || !res.Baseline.Passed {
		t.Fatal("baseline ran against the original address and should pass")
	}
}

func TestSustainedCheckOnBrokenAppStillShowsFaultManifested(t *testing.T) {
	y := strings.Replace(resilienceSustainYAML, "NAME", "sustain-manifest", 1)
	f := newFake()
	l, _ := led(t)
	start := time.Now()
	res, err := Run(context.Background(), scen(t, y), f, nil, l)
	if err == nil && res == nil {
		t.Fatal("no result")
	}
	if res.FaultManifested == nil || !*res.FaultManifested {
		t.Fatalf("a dead app with a sustained check must show the fault manifested: %+v err=%v", res, err)
	}
	if time.Since(start) > 8*time.Second {
		t.Fatalf("manifest should not wait out its deadline: %s", time.Since(start))
	}
}

const resilienceSustainYAML = `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: NAME}
mode: resilience
app: {image: img, port: 80, health: {path: /}}
faults:
  - {id: kill, type: process_kill, target: app}
checks:
  - {id: up, type: http, path: /, sustain: 300ms}
limits: {setup: 2s, manifest: 5s, grade: 1s, teardown: 2s}
`

func parseIncidentUnchecked(t *testing.T, y string) *scenario.Scenario {
	t.Helper()
	s, err := scenario.Parse(strings.NewReader(y))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEvidenceFailurePreventsSetupAndScore(t *testing.T) {
	f := newFake()
	l, _ := led(t)
	if e := l.Close(); e != nil {
		t.Fatal(e)
	}
	res, e := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { t.Fatal("agent executed without evidence"); return nil }), l)
	if e == nil || res == nil || res.Scored || res.Passed || res.Reason != "evidence_write_failed" {
		t.Fatalf("res=%+v err=%v", res, e)
	}
	if len(f.injected) > 0 || f.torndown.Load() != 1 {
		t.Fatal("evidence error lost lifecycle safety")
	}
}
func TestEvidenceFailureAfterAgentCannotPass(t *testing.T) {
	f := newFake()
	l, _ := led(t)
	res, e := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return l.Close() }), l)
	if e == nil || res == nil || res.Scored || res.Passed {
		t.Fatalf("false pass: %+v %v", res, e)
	}
	if f.torndown.Load() != 1 {
		t.Fatal("teardown omitted")
	}
}

func TestTransientInfraAtSustainedGradeCannotRecoverIntoScoredPass(t *testing.T) {
	f := newFake()
	agentDone := false
	gradeCalls := 0
	f.execFn = func(context.Context, string) (int, string, error) {
		if agentDone {
			gradeCalls++
			if gradeCalls == 2 {
				return 0, "", errors.New("transient Docker transport lost")
			}
		}
		return 0, "", nil
	}
	text := strings.Replace(yCmd, `{id: cmd, type: command, run: "true"}`, `{id: cmd, type: command, run: "true", sustain: 30ms}`, 1)
	l, _ := led(t)
	res, err := Run(context.Background(), scen(t, text), f, fnAgent(func(context.Context) error { f.healthy.Store(true); agentDone = true; return nil }), l)
	if err == nil || res.Passed || res.Scored || res.Class != failure.Environment || res.Reason != "check_infrastructure_error" || gradeCalls != 2 || f.torndown.Load() != 1 {
		t.Fatalf("infra evidence erased: %+v err%v calls%d", res, err, gradeCalls)
	}
}
