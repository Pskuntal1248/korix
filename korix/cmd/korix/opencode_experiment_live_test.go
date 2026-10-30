//go:build dockerlive

package main

import (
	"encoding/json"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Explicit live acceptance: real Docker build/run + actual pinned OpenCode,
// local scripted provider only. Not part of ordinary tests, never paid inference.
// The small package downloads its exact hash-verified vendor archive at build.
func TestLiveOpenCodeFiniteExperimentCLI(t *testing.T) { liveScopedExperimentCLI(t, "opencode") }
func TestLiveMiniSREFiniteExperimentCLI(t *testing.T)  { liveScopedExperimentCLI(t, "mini-sre") }
func TestLiveCodexFiniteExperimentCLI(t *testing.T)    { liveScopedExperimentCLI(t, "codex") }
func TestLiveCopilotFiniteExperimentCLI(t *testing.T)  { liveScopedExperimentCLI(t, "copilot") }
func TestLiveStratusFiniteExperimentCLI(t *testing.T)  { liveScopedExperimentCLI(t, "stratus") }
func TestLiveGeminiFiniteExperimentCLI(t *testing.T)   { liveScopedExperimentCLI(t, "gemini") }
func liveScopedExperimentCLI(t *testing.T, client string) {
	flag := "KORIX_RUN_LIVE_" + strings.ToUpper(strings.ReplaceAll(client, "-", "_"))
	if os.Getenv(flag) != "1" {
		t.Skip("explicit " + flag + "=1 required; builds real images and pinned client package")
	}
	if output, err := exec.Command("docker", "info").CombinedOutput(); err != nil {
		t.Fatalf("Docker unavailable, acceptance unverified: %v %s", err, output)
	}
	root := t.TempDir()
	project := filepath.Join(root, "project")
	os.MkdirAll(filepath.Join(project, "app"), 0700)
	for _, name := range []string{"Dockerfile", "entrypoint.sh", "www/index.html"} {
		body, err := os.ReadFile(filepath.Join("..", "..", "test", "agent-e2e", "app", name))
		if err != nil {
			t.Fatal(err)
		}
		destination := filepath.Join(project, "app", name)
		os.MkdirAll(filepath.Dir(destination), 0700)
		if err = os.WriteFile(destination, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	yml := `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: live-scoped-finite}
mode: custom_fault
app:
  build: {context: app, port: 8080}
  health: {path: /}
faults:
  - {id: fault, type: config_failure, target: app, params: {key: APP_MODE, value: broken}}
agent:
  runtime: command
  entrypoint: python3 /opt/korix/launch.py
  build: {context: agent}
  tools: [get_env, set_env, llm, submit]
  visibleEnv: [APP_MODE]
  task: Repair the serving app using scoped tools and submit for independent grading.
  llm: {endpoint: 'https://placeholder.invalid', model: fake-only, keyEnv: KORIX_LIVE_FAKE_ONLY, maxTokens: 1024, maxCalls: 3, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 0.05}
checks:
  - {id: up, type: http, path: /}
limits: {setup: 3m, manifest: 3s, agent: 60s, grade: 30s, teardown: 30s}
`
	if client == "codex" || client == "gemini" || client == "stratus" {
		yml = strings.Replace(yml, "llm: {endpoint:", "llm: {nativeEnvelope: full-client, endpoint:", 1)
	}
	if client == "stratus" {
		yml = strings.Replace(yml, "tools: [get_env, set_env, llm, submit]", "tools: [get_env, set_env, app_status, app_metrics, http_get, llm, submit_diagnosis, submit]", 1)
		yml = strings.Replace(yml, "maxCalls: 3", "maxCalls: 5", 1)
		yml += "\ndiagnosis: {component: app, cause: private-authored-cause}\n"
	}
	scenarioPath := filepath.Join(project, "scenario.yaml")
	os.WriteFile(scenarioPath, []byte(yml), 0600)
	code, catalog, errs := do("agent-catalog", scenarioPath)
	if code != 0 {
		t.Fatal(code, errs)
	}
	catalogPath := filepath.Join(root, "tools.json")
	os.WriteFile(catalogPath, []byte(catalog), 0600)
	pack := exec.Command("python3", "-m", "korix_adapter.opencode_package", "--build-download", "--license", "adapter-image/OPENCODE-LICENSE", "--catalog", catalogPath, "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--max-tokens", "1024", "--destination", filepath.Join(project, "agent"))
	if client == "stratus" {
		if os.Getenv("KORIX_STRATUS_SOURCE") == "" || os.Getenv("KORIX_STRATUS_WHEELS") == "" {
			t.Fatal("exact reviewed Stratus source and offline wheels required")
		}
		pack = exec.Command("python3", "-m", "korix_adapter.stratus_package", "--source", os.Getenv("KORIX_STRATUS_SOURCE"), "--wheels", os.Getenv("KORIX_STRATUS_WHEELS"), "--catalog", catalogPath, "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--destination", filepath.Join(project, "agent"), "--workflow", "--thresholds", `{"cpu_percent":100}`, "--http-contract", `{"path":"/","status":200}`)
	}
	if client == "mini-sre" {
		if os.Getenv("KORIX_MINI_SRE_SOURCE") == "" || os.Getenv("KORIX_MINI_WHEELS") == "" {
			t.Fatal("exact reviewed upstream source and offline wheel directory required")
		}
		pack = exec.Command("python3", "-m", "korix_adapter.mini_package", "--source", os.Getenv("KORIX_MINI_SRE_SOURCE"), "--wheels", os.Getenv("KORIX_MINI_WHEELS"), "--catalog", catalogPath, "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--destination", filepath.Join(project, "agent"))
	}
	if client == "codex" || client == "copilot" || client == "gemini" {
		base := os.Getenv("KORIX_LIVE_CLIENT_BASE")
		if base == "" {
			t.Fatal("explicit reviewed immutable linux/amd64 Python base required; Gemini also needs Node20+, Copilot needs glibc")
		}
		args := []string{"-m", "korix_adapter." + client + "_package", "--base", base, "--controller-generation", "--destination", filepath.Join(project, "agent")}
		switch client {
		case "codex":
			args = append(args, "--catalog", catalogPath, "--license-file", "adapter-image/CODEX-LICENSE", "--notice-file", "adapter-image/CODEX-NOTICE")
		case "copilot":
			args = append(args, "--build-download", "--catalog-file", catalogPath, "--license-file", "adapter-image/COPILOT-LICENSE.md", "--cap", "1024")
		case "gemini":
			args = append(args, "--build-download", "--catalog", catalogPath)
		}
		pack = exec.Command("python3", args...)
	}
	pack.Dir = filepath.Join("..", "..", "agents")
	if output, err := pack.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	isolatedUserConfig(t)
	t.Setenv("KORIX_LIVE_FAKE_ONLY", "synthetic-not-a-provider-key")
	expectedCalls := int32(3)
	if client == "stratus" {
		expectedCalls = 5
	}
	var hits atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		number := hits.Add(1)
		if number > expectedCalls {
			t.Error("unexpected inference after allowance")
			w.WriteHeader(400)
			return
		}
		tool, args := "submit", "{}"
		if number == 2 {
			tool, args = "set_env", `{"key":"APP_MODE","value":"ok"}`
		}
		if client == "stratus" {
			if number == 1 || number == 3 {
				tool, args = "submit_diagnosis", `{"component":"app","cause":"private-authored-cause"}`
			}
			if number == 2 || number == 5 {
				tool, args = "submit", "{}"
			}
			if number == 4 {
				tool, args = "set_env", `{"key":"APP_MODE","value":"ok"}`
			}
		}
		if client == "mini-sre" {
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: "```bash\nkorix-tool " + tool + " " + args + "\n```"}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: fmt.Sprint(number), Type: "function", Function: llmbroker.FunctionCall{Name: tool, Arguments: args}}}}}}, "usage": map[string]any{"cost": 0.0001, "prompt_tokens": 10, "completion_tokens": 5}})
	}))
	defer provider.Close()
	previous := newBroker
	defer func() { newBroker = previous }()
	newBroker = func(c llmbroker.Config) (gateway.Broker, error) {
		c.Endpoint = provider.URL
		c.AllowLoopbackHTTP = true
		return llmbroker.New(c)
	}
	budget := filepath.Join(root, "allowance.json")
	os.WriteFile(budget, []byte(fmt.Sprintf(`{"max_usd":0.05,"max_calls":%d,"max_tokens":150000,"max_steps":100,"max_seconds":900}`, expectedCalls)), 0600)
	output := filepath.Join(root, "results")
	code, text, errs := do("run", "--project", project, "--out", output, "--experiment", "live-scoped", "--experiment-budget", budget, "--attempts", "2", scenarioPath)
	if code != 0 || hits.Load() != expectedCalls {
		t.Fatalf("live acceptance failed, not verified: code%d calls%d %s %s", code, hits.Load(), text, errs)
	}
	for index, id := range []string{"live-scoped-a001", "live-scoped-a002"} {
		body, err := os.ReadFile(filepath.Join(output, id, "result.json"))
		if err != nil {
			t.Fatal(err)
		}
		var result runner.Result
		if err = json.Unmarshal(body, &result); err != nil || !result.Scored || result.Passed != (index == 1) || result.CleanupError != "" || result.Baseline == nil || !result.Baseline.Passed || result.FaultManifested == nil || !*result.FaultManifested {
			t.Fatal("lifecycle evidence inconsistent", string(body), err)
		}
	}
	code, text, errs = do("inspect-experiment", "--out", output)
	if code != 0 || !strings.Contains(text, fmt.Sprintf(`"aggregate_model_calls": %d`, expectedCalls)) || !strings.Contains(text, fmt.Sprintf(`"aggregate_tokens": %d`, expectedCalls*15)) {
		t.Fatal(code, text, errs)
	}
	t.Log("Actual pinned scoped client, real Docker, local scripted inference and independent HTTP repair accepted. Not autonomous-model quality or paid billing proof.")
}
