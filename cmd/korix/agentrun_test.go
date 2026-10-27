package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// agentFake is the app side with a fault the agent can repair via set_env.
type agentFake struct {
	*fakeBackend
	mu  sync.Mutex
	env map[string]string
}

func (a *agentFake) Inject(ctx context.Context, f scenario.Fault) (runner.Injection, error) {
	a.mu.Lock()
	a.env["APP_MODE"] = "broken"
	a.mu.Unlock()
	a.fakeBackend.healthy.Store(false)
	return a.fakeBackend.Inject(ctx, f)
}
func (a *agentFake) Env(context.Context) (map[string]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := map[string]string{}
	for k, v := range a.env {
		m[k] = v
	}
	return m, nil
}
func (a *agentFake) SetEnv(_ context.Context, k, v string) (string, error) {
	a.mu.Lock()
	a.env[k] = v
	a.mu.Unlock()
	if k == "APP_MODE" && v == "ok" {
		a.fakeBackend.healthy.Store(true)
	}
	return "fake recreate.", nil
}
func (a *agentFake) AgentImage() string { return "korix-agent:fake" }

// pipeProc is the controller end of a fake `docker run -i`.
type pipeProc struct {
	in      io.WriteCloser
	out     io.Reader
	agentIn io.Reader
	agentW  io.WriteCloser
	done    chan struct{}
	once    sync.Once
}

func (p *pipeProc) Stdin() io.WriteCloser { return p.in }
func (p *pipeProc) Stdout() io.Reader     { return p.out }
func (p *pipeProc) Kill()                 { p.once.Do(func() { p.agentW.Close(); close(p.done) }) }
func (p *pipeProc) Wait() error           { <-p.done; return nil }
func (p *pipeProc) ExitCode() int         { return 0 }
func (p *pipeProc) Stderr() string        { return "" }

const agentYAML = `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: agent-cli}
mode: custom_fault
app:
  build: {context: app, port: 8080}
  health: {path: /}
faults:
  - {id: f1, type: config_failure, target: app, params: {key: APP_MODE, value: broken}}
agent:
  runtime: command
  entrypoint: python /agent/agent.py
  tools: [get_env, set_env, submit]
  visibleEnv: [APP_MODE]
  build: {context: agent}
checks:
  - {id: up, type: http, path: /}
limits: {setup: 5s, agent: 5s, grade: 5s, teardown: 5s}
`

func TestAgentRunWiringWithFakes(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	yml := filepath.Join(dir, "s.yaml")
	os.WriteFile(yml, []byte(agentYAML), 0o644)
	fb := &fakeBackend{}
	useFake(t, fb)
	af := &agentFake{fakeBackend: fb, env: map[string]string{"APP_MODE": "ok", "DB_PASSWORD": "pw-secret"}}

	var args []string
	var execs []string
	oldB, oldS, oldE := newAgentBackend, agentStart, agentExec
	t.Cleanup(func() { newAgentBackend, agentStart, agentExec = oldB, oldS, oldE })
	newAgentBackend = func(string, string) agentBackend { return af }
	var proc *pipeProc
	agentStart = func(ctx context.Context, a ...string) (dockercli.Proc, error) {
		args = a
		reqR, reqW := io.Pipe()
		resR, resW := io.Pipe()
		proc = &pipeProc{in: resW, out: reqR, agentIn: resR, agentW: reqW, done: make(chan struct{})}
		go func() { // the scripted agent
			sc := bufio.NewScanner(resR)
			ask := func(tool string, m map[string]string) gateway.Response {
				b, _ := json.Marshal(gateway.Request{Tool: tool, Args: m})
				reqW.Write(append(b, '\n'))
				var r gateway.Response
				if sc.Scan() {
					json.Unmarshal(sc.Bytes(), &r)
				}
				return r
			}
			ask("get_env", nil)
			ask("set_env", map[string]string{"key": "APP_MODE", "value": "ok-value-xyz"})
			af.SetEnv(ctx, "APP_MODE", "ok") // the fake treats "ok" as the repair
			ask("submit", nil)
		}()
		return proc, nil
	}
	agentExec = func(ctx context.Context, a ...string) (string, error) {
		execs = append(execs, strings.Join(a, " "))
		proc.once.Do(func() { proc.agentW.Close(); close(proc.done) })
		return "", nil
	}

	out := filepath.Join(dir, "out")
	c, so, se := do("run", "--project", dir, "--out", out, yml)
	if c != 0 {
		t.Fatalf("exit %d\n%s\n%s", c, so, se)
	}
	raw, _ := os.ReadFile(filepath.Join(out, "result.json"))
	if !strings.Contains(string(raw), `"passed": true`) || !strings.Contains(string(raw), `"scored": true`) {
		t.Fatalf("%s", raw)
	}
	audit, _ := os.ReadFile(filepath.Join(out, "gateway-audit.log"))
	if !strings.Contains(string(audit), "set_env APP_MODE=<redacted>") || strings.Contains(string(audit), "ok-value-xyz") {
		t.Fatalf("audit:\n%s", audit)
	}
	j := strings.Join(args, " ")
	if !strings.Contains(j, "korix-agent:fake python /agent/agent.py") || !strings.Contains(j, "--network none") {
		t.Fatalf("agent args: %s", j)
	}
	if len(execs) == 0 {
		t.Error("agent container not removed")
	}
}

func TestAgentSupportRefusals(t *testing.T) {
	s := parseS(t, strings.Replace(agentYAML, "tools: [get_env, set_env, submit]", "tools: [shell, submit]", 1))
	if err := agentSupport(s); err == nil || !strings.Contains(err.Error(), "shell") {
		t.Fatalf("%v", err)
	}
	s = parseS(t, strings.Replace(agentYAML, "  build: {context: agent}\n", "", 1))
	if err := agentSupport(s); err == nil || !strings.Contains(err.Error(), "container") {
		t.Fatalf("%v", err)
	}
}

func parseS(t *testing.T, y string) *scenario.Scenario {
	t.Helper()
	s, err := scenario.Parse(strings.NewReader(y))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestShippedAgentScenarioIsValidAndRunnable(t *testing.T) {
	s, err := scenario.Load("../../test/agent-e2e/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckPaths("../../test/agent-e2e"); err != nil {
		t.Fatal(err)
	}
	if err := agentSupport(s); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s.Agent.AgentTask(), "APP_MODE") || strings.Contains(s.Agent.AgentTask(), "config") {
		t.Error("the task must not reveal the fault")
	}
}

func TestShippedModelScenarioIsValidAndUnrunnableWithoutKey(t *testing.T) {
	s, err := scenario.Load("../../test/agent-llm/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckPaths("../../test/agent-llm"); err != nil {
		t.Fatal(err)
	}
	if err := agentSupport(s); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s.Agent.AgentTask(), "broken") {
		t.Error("the task must not reveal the injected value")
	}
	t.Setenv("KORIX_LLM_KEY", "")
	if _, _, err := newAgent(s, &agentFake{}, "r1", t.TempDir()); err == nil {
		t.Error("newAgent must refuse when the key variable is empty")
	}
}
