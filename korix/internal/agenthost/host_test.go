package agenthost_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// This test wires the real runner, agent host, gateway server and a real
// local HTTP listener, with a simulated app and a scripted agent. Nothing here
// is Docker or a model: it checks the control-plane logic only.

type simApp struct {
	mu   sync.Mutex
	env  map[string]string
	srv  *httptest.Server
	torn bool
}

func newSim() *simApp {
	a := &simApp{env: map[string]string{"APP_MODE": "ok", "DB_PASSWORD": "pw-secret-1"}}
	a.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.env["APP_MODE"] == "ok" {
			w.WriteHeader(200)
			return
		}
		w.WriteHeader(500)
	}))
	return a
}

func (a *simApp) Setup(context.Context, *scenario.Scenario) error       { return nil }
func (a *simApp) WaitHealthy(context.Context, *scenario.Scenario) error { return nil }
func (a *simApp) Inject(_ context.Context, f scenario.Fault) (runner.Injection, error) {
	a.mu.Lock()
	a.env["APP_MODE"] = "broken"
	a.mu.Unlock()
	return runner.Injection{Applied: true, Evidence: "sim"}, nil
}
func (a *simApp) CheckEnv() *checks.Env { return &checks.Env{BaseURL: a.srv.URL} }
func (a *simApp) Teardown(context.Context) error {
	a.torn = true
	a.srv.Close()
	return nil
}
func (a *simApp) Env(context.Context) (map[string]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := map[string]string{}
	for k, v := range a.env {
		m[k] = v
	}
	return m, nil
}
func (a *simApp) SetEnv(_ context.Context, k, v string) (string, error) {
	a.mu.Lock()
	a.env[k] = v
	a.mu.Unlock()
	return "sim app recreated.", nil
}

type loopback struct{ fail bool }

func (l loopback) Listen(context.Context) (net.Listener, string, error) {
	if l.fail {
		return nil, "", errors.New("no port")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	return ln, "http://" + ln.Addr().String(), nil
}

// scripted is the "agent": a function run with the launch info.
type scripted struct {
	fn    func(ctx context.Context, l agenthost.Launch) error
	done  chan struct{}
	stops int
	got   agenthost.Launch
}

func (s *scripted) Start(ctx context.Context, l agenthost.Launch) error {
	s.got, s.done = l, make(chan struct{})
	go func() { defer close(s.done); _ = s.fn(ctx, l) }()
	return nil
}
func (s *scripted) Wait(ctx context.Context) error {
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *scripted) Stop(context.Context) error { s.stops++; return nil }

func call(l agenthost.Launch, tool string, args map[string]string) (int, gateway.Response) {
	b, _ := json.Marshal(gateway.Request{Tool: tool, Args: args})
	req, _ := http.NewRequest(http.MethodPost, l.GatewayURL+"/v1/call", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+l.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, gateway.Response{Error: err.Error()}
	}
	defer resp.Body.Close()
	var r gateway.Response
	_ = json.NewDecoder(resp.Body).Decode(&r)
	return resp.StatusCode, r
}

const yml = `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: t}
mode: custom_fault
app:
  build: {context: ., port: 80}
  health: {path: /}
faults:
  - {id: f1, type: process_kill, target: app, params: {mode: crash}}
agent:
  runtime: python
  entrypoint: a.py
  tools: [get_env, set_env, submit]
  visibleEnv: [APP_MODE]
checks:
  - {id: up, type: http, path: /}
limits: {setup: 2s, agent: 1s, grade: 2s, teardown: 2s}
`

type rig struct {
	app   *simApp
	host  *agenthost.Host
	agent *scripted
	audit *[]string
	s     *scenario.Scenario
	// hostStream, when set, is used instead of host (see stream_test.go).
	hostStream runner.Agent
}

func newRig(t *testing.T, tr agenthost.Transport, fn func(context.Context, agenthost.Launch) error) *rig {
	t.Helper()
	s, err := scenario.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	pol, err := gateway.NewPolicy(s.Agent.Tools, nil, gateway.Limits{CallTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	app := newSim()
	var audit []string
	var mu sync.Mutex
	srv := &gateway.Server{Policy: pol, Exec: app, VisibleEnv: map[string]bool{"APP_MODE": true},
		Audit: func(l string) { mu.Lock(); audit = append(audit, l); mu.Unlock() }}
	ag := &scripted{fn: fn}
	return &rig{app: app, agent: ag, audit: &audit, s: s,
		host: &agenthost.Host{Server: srv, Transport: tr, Launcher: ag, Task: s.Agent.AgentTask(), StopTimeout: time.Second}}
}

func (r *rig) run(t *testing.T) (*runner.Result, error, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "l.jsonl")
	l, err := ledger.Open(p, "r")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	res, err := runner.Run(context.Background(), r.s, r.app, r.host, l)
	return res, err, p
}

func TestScriptedAgentRepairsTheAppThroughTheGateway(t *testing.T) {
	var seen string
	r := newRig(t, loopback{}, func(ctx context.Context, l agenthost.Launch) error {
		_, e := call(l, "get_env", nil)
		seen = e.Output
		if code, _ := call(l, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"}); code != 200 {
			return errors.New("set_env failed")
		}
		call(l, "submit", nil)
		return nil
	})
	res, err, _ := r.run(t)
	if err != nil || !res.Passed || !res.Scored {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if res.Baseline == nil || !res.Baseline.Passed || res.FaultManifested == nil || !*res.FaultManifested {
		t.Fatalf("baseline/manifest: %+v", res)
	}
	if !strings.Contains(seen, "APP_MODE=broken") || !strings.Contains(seen, "(1 other variables set; names and values hidden)") || strings.Contains(seen, "DB_PASSWORD") || strings.Contains(seen, "pw-secret-1") {
		t.Errorf("agent view wrong:\n%s", seen)
	}
	// The agent was given the task and a way in, and nothing about the fault or checks.
	got := r.agent.got
	if got.Task != scenario.DefaultAgentTask || got.Token == "" || !strings.HasPrefix(got.GatewayURL, "http://127.0.0.1:") {
		t.Errorf("launch: %+v", got)
	}
	for _, leak := range []string{"process_kill", "crash", "checks", "f1", "baseline"} {
		if strings.Contains(got.Task+got.GatewayURL, leak) {
			t.Errorf("launch carries %q", leak)
		}
	}
	if strings.Contains(strings.Join(*r.audit, "\n"), got.Token) {
		t.Error("token in audit")
	}
	if r.agent.stops == 0 {
		t.Error("the agent was never stopped")
	}
	if code, _ := call(got, "get_env", nil); code == 200 {
		t.Error("the gateway still answers after the agent phase")
	}
}

func TestAgentThatSubmitsWithoutRepairFailsAsAnAppResult(t *testing.T) {
	r := newRig(t, loopback{}, func(ctx context.Context, l agenthost.Launch) error {
		call(l, "submit", nil)
		return nil
	})
	res, _, _ := r.run(t)
	if res.Passed || !res.Scored || res.Class != failure.App || res.Reason != "checks_failed" {
		t.Fatalf("%+v", res)
	}
}

func TestAgentExitingWithoutSubmitIsAnAgentFailure(t *testing.T) {
	r := newRig(t, loopback{}, func(context.Context, agenthost.Launch) error { return nil })
	res, _, _ := r.run(t)
	if res.Passed || !res.Scored || res.Class != failure.Agent || res.Reason != "agent_exited_without_submit" {
		t.Fatalf("%+v", res)
	}
}

func TestAgentThatNeverEndsTimesOut(t *testing.T) {
	r := newRig(t, loopback{}, func(ctx context.Context, l agenthost.Launch) error { <-ctx.Done(); return nil })
	res, _, _ := r.run(t)
	if res.Class != failure.Agent || res.Reason != "agent_timeout" {
		t.Fatalf("%+v", res)
	}
}

func TestGatewayThatCannotStartIsNotTheAgentsFault(t *testing.T) {
	r := newRig(t, loopback{fail: true}, func(context.Context, agenthost.Launch) error { return nil })
	res, _, _ := r.run(t)
	if res.Scored || res.Class != failure.Environment || res.Reason != "gateway_listen_failed" {
		t.Fatalf("%+v", res)
	}
	if !r.app.torn {
		t.Error("teardown did not run")
	}
}

func (r *rig) runStream(t *testing.T) (*runner.Result, error, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "l.jsonl")
	l, err := ledger.Open(p, "r")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	res, err := runner.Run(context.Background(), r.s, r.app, r.hostStream, l)
	return res, err, p
}
