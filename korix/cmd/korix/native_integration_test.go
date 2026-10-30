package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// Opt-in integration runs the ACTUAL LangGraph agent process and HTTP broker
// against a simulated app/backend and scripted native provider. It is NOT a
// real Docker test and says nothing about model intelligence or billing.
func TestNativeLangGraphCLIWithFakeProviderAndBackend(t *testing.T) { nativeCLI(t, false) }
func TestNativeLangGraphProcessRestartIncidentWithFakeProviderAndBackend(t *testing.T) {
	nativeCLI(t, true)
}
func nativeCLI(t *testing.T, process bool) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("set KORIX_NATIVE_PYTHON to a Python with pinned agent requirements")
	}
	t.Setenv("OPENROUTER_API_KEY", "fake-native-key")
	hits := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []llmbroker.Message `json:"messages"`
			Tools    []llmbroker.Tool    `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		wantTools := 4
		if process {
			wantTools = 5
		}
		if len(req.Tools) != wantTools {
			t.Error("controller schemas missing")
		}
		if hits > 0 && req.Messages[len(req.Messages)-1].ToolCallID != "step-"+string(rune('0'+hits-1)) {
			t.Error("tool call ID lost")
		}
		names := []string{"http_get", "get_env", "set_env", "submit"}
		if process {
			names = []string{"http_get", "get_env", "restart_app", "submit"}
		}
		if hits >= len(names) {
			t.Error("unexpected model call")
			return
		}
		args := "{}"
		if hits == 0 {
			args = `{"path":"/"}`
		}
		if hits == 2 && !process {
			args = `{"key":"APP_MODE","value":"ok"}`
		}
		msg := llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: "step-" + string(rune('0'+hits)), Type: "function", Function: llmbroker.FunctionCall{Name: names[hits], Arguments: args}}}}
		hits++
		// Measured usage settles the shared token reserve. Missing usage is
		// deliberately conservative and is covered by unknown-usage tests.
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": msg}}, "usage": map[string]any{"cost": 0.00001, "prompt_tokens": 32, "completion_tokens": 16}})
	}))
	defer provider.Close()
	project := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		os.MkdirAll(filepath.Join(project, d), 0755)
	}
	yml := strings.Replace(agentYAML, "tools: [get_env, set_env, submit]", "tools: [get_env, set_env, http_get, llm, submit]", 1)
	yml = strings.Replace(yml, "  visibleEnv: [APP_MODE]", "  visibleEnv: [APP_MODE]\n  task: App documentation says APP_MODE is ok in normal operation; fix it.\n  llm: {endpoint: 'https://placeholder.invalid', model: fake, keyEnv: OPENROUTER_API_KEY, maxTokens: 512, maxTotalTokens: 20000, maxCalls: 5, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 0.05, reasoningEffort: none}", 1)
	yml = strings.Replace(yml, "mode: custom_fault", "mode: incident_library", 1)
	start := strings.Index(yml, "faults:")
	end := strings.Index(yml[start:], "agent:") + start
	yml = yml[:start] + "incident: {id: config-propagation-invalid, version: '1', target: app, key: APP_MODE, value: broken, expectedCheck: up}\n" + yml[end:]
	if process {
		yml = strings.Replace(yml, "tools: [get_env, set_env, http_get, llm, submit]", "tools: [get_env, set_env, restart_app, http_get, llm, submit]", 1)
		yml = strings.Replace(yml, "id: config-propagation-invalid, version: '1', target: app, key: APP_MODE, value: broken", "id: service-process-crash, version: '1', target: app", 1)
	}

	// The public own-app compiler, not a directly authored internal scenario,
	// supplies this single-container run input. Preservation is independent.
	parsed, e := scenario.Parse(strings.NewReader(yml))
	if e != nil {
		t.Fatal(e)
	}
	parsed.Checks = append(parsed.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"})
	parsed.Preserve = []string{"unrelated"}
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: parsed.Metadata.Name, Single: &onboarding.Single{Image: parsed.App.Image, Build: parsed.App.Build, Port: parsed.App.Port, Health: parsed.App.Health, WritablePaths: parsed.App.WritablePaths}, Incident: *parsed.Incident, Agent: parsed.Agent, Checks: parsed.Checks, Preserve: parsed.Preserve, Limits: parsed.Limits}
	profileBytes, e := yaml.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	profilePath := filepath.Join(project, "owned-input.yaml")
	os.WriteFile(profilePath, profileBytes, 0600)
	code, generated, errs := do("onboard", "--project", project, "--scenario", profilePath)
	if code != 0 {
		t.Fatal(code, errs)
	}
	yml = generated
	path := filepath.Join(project, "own-app.yaml")
	os.WriteFile(path, []byte(yml), 0600)
	fb := &fakeBackend{}
	useFake(t, fb)
	fb.srv.Close()
	fb.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/unrelated" && !fb.healthy.Load() {
			w.WriteHeader(500)
		}
	}))
	af := &agentFake{fakeBackend: fb, env: map[string]string{"APP_MODE": "ok"}}
	oldB, oldS, oldE, oldBroker := newAgentBackend, agentStart, agentExec, newBroker
	t.Cleanup(func() { newAgentBackend, agentStart, agentExec, newBroker = oldB, oldS, oldE, oldBroker })
	newAgentBackend = func(string, string) agentBackend { return af }
	newBroker = func(c llmbroker.Config) (gateway.Broker, error) {
		c.Endpoint = provider.URL
		c.AllowLoopbackHTTP = true
		return llmbroker.New(c)
	}
	script, _ := filepath.Abs("../../test/agent-llm/agent/agent.py")
	var proc *pipeProc
	agentStart = func(ctx context.Context, args ...string) (dockercli.Proc, error) {
		if !strings.Contains(strings.Join(args, " "), "--network none") {
			t.Error("runtime isolation flags missing")
		}
		reqR, reqW := io.Pipe()
		resR, resW := io.Pipe()
		proc = &pipeProc{in: resW, out: reqR, agentIn: resR, agentW: reqW, done: make(chan struct{})}
		cmd := exec.CommandContext(ctx, python, script)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "KORIX_TASK=App normal APP_MODE is ok"}
		cmd.Stdin = resR
		cmd.Stdout = reqW
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		go func() { _ = cmd.Wait(); proc.once.Do(func() { reqW.Close(); close(proc.done) }) }()
		return proc, nil
	}
	agentExec = func(context.Context, ...string) (string, error) {
		proc.once.Do(func() { proc.agentW.Close(); close(proc.done) })
		return "", nil
	}
	output := filepath.Join(project, "result")
	code, so, se := do("run", "--project", project, "--out", output, path)
	if code != 0 {
		t.Fatalf("run exit %d\n%s\n%s", code, so, se)
	}
	result, _ := os.ReadFile(filepath.Join(output, "result.json"))
	if !strings.Contains(string(result), `"passed": true`) || !strings.Contains(string(result), `"fault_manifested": true`) {
		t.Fatalf("independent grading failed: %s", result)
	}
	manifest, err := os.ReadFile(filepath.Join(output, "incident-manifest.json"))
	provenance := "Inspired mechanism only"
	if process {
		provenance = "Authored process-crash archetype"
	}
	if err != nil || !strings.Contains(string(manifest), provenance) {
		t.Fatalf("missing provenance: %s %v", manifest, err)
	}
	if !strings.Contains(string(result), `"mode": "incident_library"`) {
		t.Fatalf("original mode lost: %s", result)
	}
	if !fb.tornDown.Load() {
		t.Fatal("cleanup not run")
	}
	actions, e := os.ReadFile(filepath.Join(output, "tool-actions.jsonl"))
	repairTool := "set_env"
	if process {
		repairTool = "restart_app"
	}
	if e != nil || !strings.Contains(string(actions), `"tool":"`+repairTool+`"`) || strings.Contains(string(actions), "APP_MODE") {
		t.Fatal("structured actions missing or values leaked", e, string(actions))
	}
	usage, e := os.ReadFile(filepath.Join(output, "model-usage.json"))
	if e != nil || !strings.Contains(string(usage), `"cost_complete": true`) {
		t.Fatal("usage missing", e, string(usage))
	}
	trace, e := os.ReadFile(filepath.Join(output, "trajectory-private.jsonl"))
	if e != nil || !strings.Contains(string(trace), `"sequence":`) || !strings.Contains(string(trace), repairTool) || !strings.Contains(string(trace), `"response":`) {
		t.Fatal("private trajectory missing", e)
	}
	st, e := os.Stat(filepath.Join(output, "trajectory-private.jsonl"))
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("trajectory permissions", e)
	}
	code, view, se := do("inspect-run", "--out", output)
	if code != 0 || strings.Contains(view, "App documentation") || strings.Contains(view, `"trajectory-private.jsonl": [`) {
		t.Fatal("default inspector exposed private history", code, se)
	}
	code, view, se = do("inspect-run", "--out", output, "--private-trajectory")
	if code != 0 || !strings.Contains(view, `"trajectory-private.jsonl": [`) {
		t.Fatal("private history not reopenable", code, se)
	}
	if hits != 4 {
		t.Fatalf("expected4 native calls got%d", hits)
	}
}

func (a *agentFake) HTTPGet(ctx context.Context, path string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, a.srv.URL+path, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	out, _ := json.Marshal(map[string]any{"status": resp.StatusCode})
	return string(out), nil
}

func (a *agentFake) RestartApp(context.Context) (string, error) {
	a.fakeBackend.healthy.Store(true)
	return "fake current-config restart", nil
}
