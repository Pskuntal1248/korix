package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Real CLI + concrete Docker backend + real runner/gateway/ledger; only Docker
// responses and the agent process are doubles. This is NOT live Docker proof.
func TestStatelessRepairCLICompleteFailedThenRepaired(t *testing.T) {
	for _, variant := range []string{"pass", "incident-config", "incident-app-build", "app-build", "app-build-drift", "app-build-volume", "mount", "config-drift", "image-drift", "cleanup", "declared-volume", "source-drift", "prep-failure", "weak-isolation", "external-network", "directory-bound", "symlink-input"} {
		t.Run(variant, func(t *testing.T) { statelessCLICase(t, variant) })
	}
}
func TestStatelessCLIActualPackagedNativeControls(t *testing.T) {
	for _, v := range []string{"control-repair", "control-negative", "control-demo"} {
		t.Run(v, func(t *testing.T) { statelessCLICase(t, v) })
	}
}
func TestStatelessCLIActualPackagedNativeReference(t *testing.T) {
	for _, v := range []string{"native-broker", "native-broker-diagnosis", "native-broker-logs", "native-broker-crash", "native-broker-unknown", "native-broker-stability", "native-broker-preserve", "native-broker-workload"} {
		t.Run(v, func(t *testing.T) { statelessCLICase(t, v) })
	}
}
func TestStatelessCLIActualCodexClient(t *testing.T) {
	if os.Getenv("KORIX_CODEX_BINARY") == "" {
		t.Skip("optional pinned codex0.166.0 required")
	}
	statelessCLICase(t, "codex")
}
func TestStatelessCLIActualStratusGraph(t *testing.T) {
	if os.Getenv("KORIX_STRATUS_PYTHON") == "" || os.Getenv("KORIX_STRATUS_SOURCE") == "" {
		t.Skip("optional exact graph source/dependency environment required")
	}
	for _, v := range []string{"stratus-broker", "stratus-broker-diagnosis", "stratus-broker-logs", "stratus-broker-crash", "stratus-broker-unknown", "stratus-broker-stability", "stratus-broker-preserve", "stratus-broker-workload", "stratus-broker-validate", "stratus-broker-driver"} {
		t.Run(v, func(t *testing.T) { statelessCLICase(t, v) })
	}
}
func TestStatelessCLIActualCopilotClient(t *testing.T) {
	if os.Getenv("KORIX_COPILOT_BINARY") == "" {
		t.Skip("optional exact reviewed Copilot1.0.105 required")
	}
	statelessCLICase(t, "copilot")
}
func TestStatelessCLIActualOpenCodeClient(t *testing.T) {
	if os.Getenv("KORIX_OPENCODE_BINARY") == "" {
		t.Skip("optional pinned OpenCode1.19.5 required")
	}
	statelessCLICase(t, "opencode")
}
func TestStatelessCLIActualOpenCodeBudgetedBridge(t *testing.T) {
	if os.Getenv("KORIX_OPENCODE_BINARY") == "" {
		t.Skip("optional pinned OpenCode1.19.5 required")
	}
	for _, variant := range []string{"opencode-broker", "opencode-broker-unknown", "opencode-broker-diagnosis", "opencode-broker-logs", "opencode-broker-crash"} {
		t.Run(variant, func(t *testing.T) { statelessCLICase(t, variant) })
	}
}
func TestStatelessCLIActualGeminiClient(t *testing.T) {
	if os.Getenv("KORIX_GEMINI_BINARY") == "" {
		t.Skip("optional Gemini CLI0.66.0 required")
	}
	statelessCLICase(t, "gemini")
}
func TestStatelessCLIActualMiniSREScopedLoop(t *testing.T) {
	if os.Getenv("KORIX_MINI_SRE_SOURCE") == "" {
		t.Skip("optional exact reviewed upstream mini_sre source required")
	}
	for _, variant := range []string{"mini-sre-broker", "mini-sre-broker-diagnosis", "mini-sre-broker-logs", "mini-sre-broker-crash", "mini-sre-broker-unknown", "mini-sre-broker-stability", "mini-sre-broker-preserve", "mini-sre-broker-workload", "mini-sre-broker-observe"} {
		t.Run(variant, func(t *testing.T) { statelessCLICase(t, variant) })
	}
}
func TestStatelessCLIActualCopilotBudgetedBridge(t *testing.T) {
	if os.Getenv("KORIX_COPILOT_BINARY") == "" {
		t.Skip("optional pinned Copilot1.0.105 required")
	}
	for _, variant := range []string{"copilot-broker", "copilot-broker-unknown", "copilot-broker-diagnosis", "copilot-broker-logs", "copilot-broker-crash"} {
		t.Run(variant, func(t *testing.T) { statelessCLICase(t, variant) })
	}
}
func TestStatelessCLIActualGeminiBudgetedBridge(t *testing.T) {
	if os.Getenv("KORIX_GEMINI_PACKAGE") == "" {
		t.Skip("optional exact Gemini0.66.0 package required")
	}
	for _, v := range []string{"gemini-broker", "gemini-broker-unknown", "gemini-broker-diagnosis", "gemini-broker-logs", "gemini-broker-crash"} {
		t.Run(v, func(t *testing.T) { statelessCLICase(t, v) })
	}
}
func TestStatelessCLIActualCodexBudgetedBridge(t *testing.T) {
	if os.Getenv("KORIX_CODEX_BINARY") == "" {
		t.Skip("optional exact Codex0.166.0 required")
	}
	for _, v := range []string{"codex-broker", "codex-broker-unknown", "codex-broker-diagnosis", "codex-broker-logs", "codex-broker-crash"} {
		t.Run(v, func(t *testing.T) { statelessCLICase(t, v) })
	}
}
func statelessCLICase(t *testing.T, variant string) {
	codexBridge := strings.HasPrefix(variant, "codex-broker")
	if codexBridge {
		variant = strings.Replace(variant, "codex-broker", "gemini-broker", 1)
	}

	// Reuse identical independent fixtures/assertions for both pinned bridges.
	geminiBridge := strings.HasPrefix(variant, "gemini-broker")
	if geminiBridge {
		variant = strings.Replace(variant, "gemini-broker", "opencode-broker", 1)
	}
	copilotBridge := strings.HasPrefix(variant, "copilot-broker")
	if copilotBridge {
		variant = strings.Replace(variant, "copilot-broker", "opencode-broker", 1)
	}
	root := t.TempDir()
	configRoot := isolatedUserConfig(t)
	project := filepath.Join(root, "project")
	os.MkdirAll(filepath.Join(project, "agent"), 0700)
	os.WriteFile(filepath.Join(project, "agent", "Dockerfile"), []byte("FROM scratch\n"), 0600)
	if strings.HasPrefix(variant, "opencode-broker") {
		// Use the actual small-context packager before the same CLI snapshots it.
		os.RemoveAll(filepath.Join(project, "agent"))
		packageCommand := osexec.Command("python3", "-m", "korix_adapter.opencode_package", "--build-download", "--license", "adapter-image/OPENCODE-LICENSE", "--catalog", filepath.Join(root, "packaged-tools.json"), "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--max-tokens", "1024", "--destination", filepath.Join(project, "agent"))
		if copilotBridge {
			packageCommand = osexec.Command("python3", "-m", "korix_adapter.copilot_package", "--build-download", "--license-file", "adapter-image/COPILOT-LICENSE.md", "--catalog-file", filepath.Join(root, "packaged-tools.json"), "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--cap", "1024", "--controller-generation", "--destination", filepath.Join(project, "agent"))
		}

		if geminiBridge {
			packageCommand = osexec.Command("python3", "-m", "korix_adapter.gemini_package", "--build-download", "--catalog", filepath.Join(root, "packaged-tools.json"), "--base", "python-node@sha256:"+strings.Repeat("a", 64), "--controller-generation", "--destination", filepath.Join(project, "agent"))
		}
		if codexBridge {
			packageCommand = osexec.Command("python3", "-m", "korix_adapter.codex_package", "--catalog", filepath.Join(root, "packaged-tools.json"), "--license-file", "adapter-image/CODEX-LICENSE", "--notice-file", "adapter-image/CODEX-NOTICE", "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--controller-generation", "--destination", filepath.Join(project, "agent"))
		}

		seed := filepath.Join(root, "catalog-scenario.yaml")
		if err := os.WriteFile(seed, []byte(func() string {
			if variant == "opencode-broker-logs" || variant == "mini-sre-broker-logs" || (variant == "native-broker-logs" || variant == "stratus-broker-logs") {
				return strings.Replace(agentYAML, "tools: [get_env, set_env, submit]", "tools: [get_env, set_env, logs, app_status, app_metrics, submit]", 1)
			}
			if variant == "opencode-broker-diagnosis" || variant == "mini-sre-broker-diagnosis" || (variant == "native-broker-diagnosis" || variant == "stratus-broker-diagnosis") {
				return strings.Replace(agentYAML, "tools: [get_env, set_env, submit]", "tools: [get_env, set_env, submit_diagnosis, submit]", 1)
			}
			if strings.HasSuffix(variant, "-crash") {
				return strings.Replace(agentYAML, "tools: [get_env, set_env, submit]", "tools: [get_env, restart_app, submit]", 1)
			}
			return agentYAML
		}()), 0600); err != nil {
			t.Fatal(err)
		}
		code, catalogJSON, errs := do("agent-catalog", seed)
		if code != 0 {
			t.Fatal(code, errs)
		}
		if err := os.WriteFile(filepath.Join(root, "packaged-tools.json"), []byte(catalogJSON), 0600); err != nil {
			t.Fatal(err)
		}
		packageCommand.Dir = filepath.Join("..", "..", "agents")
		if output, err := packageCommand.CombinedOutput(); err != nil {
			t.Fatal(err, string(output))
		}
	}
	if variant == "directory-bound" {
		for n := 0; n < 1024; n++ {
			os.Mkdir(filepath.Join(project, "agent", fmt.Sprint(n)), 0700)
		}
	}
	if variant == "symlink-input" {
		os.Symlink("Dockerfile", filepath.Join(project, "agent", "link"))
	}
	yml := strings.Replace(agentYAML, "build: {context: app, port: 8080}", "image: test-app:local\n  port: 8080", 1)
	yml = strings.Replace(yml, "limits: {setup: 5s", "limits: {manifest: 1s, setup: 5s", 1)
	if strings.HasPrefix(variant, "opencode-broker") || strings.HasPrefix(variant, "mini-sre-broker") || (strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker")) {
		t.Setenv("KORIX_TEST_FAKE_KEY", "local-fake-controller-key")
		yml = strings.Replace(yml, "tools: [get_env, set_env, submit]", "tools: [get_env, set_env, llm, submit]", 1)
		yml = strings.Replace(yml, "  visibleEnv: [APP_MODE]", "  visibleEnv: [APP_MODE]\n  llm: {endpoint: 'https://placeholder.invalid', model: fake, keyEnv: KORIX_TEST_FAKE_KEY, maxTokens: 1024, maxCalls: 3, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 0.05}", 1)
		yml = strings.Replace(yml, "agent: 5s", "agent: 15s", 1)
	}
	if geminiBridge || variant == "stratus-broker-driver" {
		yml = strings.Replace(yml, "llm: {endpoint:", "llm: {nativeEnvelope: full-client, endpoint:", 1)
	}
	if variant == "opencode-broker-diagnosis" || variant == "mini-sre-broker-diagnosis" || (variant == "native-broker-diagnosis" || variant == "stratus-broker-diagnosis") {
		yml = strings.Replace(yml, "tools: [get_env, set_env, llm, submit]", "tools: [get_env, set_env, llm, submit_diagnosis, submit]", 1)
		yml = strings.Replace(yml, "  runtime: command", "  phases: {diagnosis: {maxCalls: 4, maxLLMCalls: 2, timeout: 10s}, repair: {maxCalls: 6, maxLLMCalls: 3, timeout: 10s}}\n  runtime: command", 1)
		yml += "\ndiagnosis: {component: app, cause: private-authored-cause}\n"
	}
	if variant == "stratus-broker-diagnosis" {
		yml = strings.Replace(yml, "tools: [get_env, set_env, llm, submit_diagnosis, submit]", "tools: [get_env, set_env, app_status, app_metrics, http_get, llm, submit_diagnosis, submit]", 1)
		yml = strings.Replace(yml, "diagnosis: {maxCalls: 4", "diagnosis: {maxCalls: 7", 1)
		yml = strings.Replace(yml, "repair: {maxCalls: 6", "repair: {maxCalls: 11", 1)
	}
	if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
		yml = strings.Replace(yml, "tools: [get_env, set_env, llm, submit]", "tools: [get_env, set_env, app_status, http_get, llm, submit_diagnosis, submit]", 1)
		yml = strings.Replace(yml, "maxCalls: 3", "maxCalls: 7", 1)
		yml = strings.Replace(yml, "  runtime: command", "  phases: {diagnosis: {maxCalls: 10, maxLLMCalls: 1, timeout: 10s}, repair: {maxCalls: 60, maxLLMCalls: 6, timeout: 10s}}\n  runtime: command", 1)
		yml += "\ndiagnosis: {component: app, cause: private-authored-cause}\n"
	}
	if variant == "mini-sre-broker-observe" {
		yml = strings.Replace(yml, "tools: [get_env, set_env, llm, submit]", "tools: [get_env, set_env, app_status, http_get, llm, submit]", 1)
	}
	if strings.HasPrefix(variant, "app-build") || variant == "incident-app-build" {
		os.MkdirAll(filepath.Join(project, "app"), 0700)
		os.WriteFile(filepath.Join(project, "app", "Dockerfile"), []byte("FROM scratch\n"), 0600)
		yml = strings.Replace(yml, "image: test-app:local\n  port: 8080", "build: {context: app, port: 8080}", 1)
	}
	if strings.HasPrefix(variant, "incident-") {
		yml = strings.Replace(yml, "mode: custom_fault", "mode: incident_library", 1)
		yml = strings.Replace(yml, "faults:\n  - {id: f1, type: config_failure, target: app, params: {key: APP_MODE, value: broken}}", "incident: {id: config-propagation-invalid, version: '1', target: app, key: APP_MODE, value: broken, expectedCheck: up}", 1)
	}
	if variant == "opencode-broker-logs" || variant == "mini-sre-broker-logs" || (variant == "native-broker-logs" || variant == "stratus-broker-logs") {
		yml = strings.Replace(yml, "tools: [get_env, set_env, llm, submit]", "tools: [get_env, set_env, llm, logs, app_status, app_metrics, submit]", 1)
		yml = strings.Replace(yml, "maxCalls: 3", "maxCalls: 6", 1)
	}
	if strings.HasSuffix(variant, "-crash") {
		yml = strings.Replace(yml, "mode: custom_fault", "mode: incident_library", 1)
		yml = strings.Replace(yml, "faults:\n  - {id: f1, type: config_failure, target: app, params: {key: APP_MODE, value: broken}}", "incident: {id: service-process-crash, version: '1', target: app, expectedCheck: up}", 1)
		yml = strings.Replace(yml, "tools: [get_env, set_env, llm, submit]", "tools: [get_env, restart_app, llm, submit]", 1)
	}
	if variant == "native-broker-workload" || variant == "stratus-broker-workload" || variant == "mini-sre-broker-workload" {
		yml += "\nworkload: {checks: [up], samples: 2, interval: 1s, duringRepair: true, maxDuringSamples: 5}\n"
		yml = strings.Replace(yml, "baseline: 1s", "baseline: 5s", 1)
		yml = strings.Replace(yml, "grade: 1s", "grade: 5s", 1)
	}
	if variant == "native-broker-stability" || variant == "stratus-broker-stability" || variant == "mini-sre-broker-stability" {
		yml += "\nstability: {samples: 2, interval: 1s}\n"
	}
	if variant == "native-broker-preserve" || variant == "stratus-broker-preserve" || variant == "mini-sre-broker-preserve" {
		yml = strings.Replace(yml, "checks:\n  - {id: up, type: http, path: /}", "checks:\n  - {id: up, type: http, path: /}\n  - {id: preserved, type: http, path: /preserved}", 1)
		yml += "\npreserve: [preserved]\n"
	}
	path := filepath.Join(project, "s.yaml")
	os.WriteFile(path, []byte(yml), 0600)
	miniPackaged := strings.HasPrefix(variant, "mini-sre-broker") && os.Getenv("KORIX_MINI_WHEELS") != ""
	if miniPackaged {
		os.RemoveAll(filepath.Join(project, "agent"))
		code, body, errText := do("agent-catalog", path)
		if code != 0 {
			t.Fatal(code, errText)
		}
		catalogPath := filepath.Join(root, "mini-catalog.json")
		os.WriteFile(catalogPath, []byte(body), 0600)
		command := osexec.Command("python3", "-m", "korix_adapter.mini_package", "--source", os.Getenv("KORIX_MINI_SRE_SOURCE"), "--wheels", os.Getenv("KORIX_MINI_WHEELS"), "--catalog", catalogPath, "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--destination", filepath.Join(project, "agent"))
		if variant == "mini-sre-broker-observe" {
			contract := filepath.Join(root, "mini-http.json")
			os.WriteFile(contract, []byte(`{"path":"/","status":200}`), 0600)
			command.Args = append(command.Args, "--observe", "--http-contract", contract)
		}
		command.Dir = filepath.Join("..", "..", "agents")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatal(err, string(output))
		}
	}
	if strings.HasPrefix(variant, "control-") {
		os.RemoveAll(filepath.Join(project, "agent"))
		code, body, errs := do("agent-catalog", path)
		if code != 0 {
			t.Fatal(code, errs)
		}
		catalog := filepath.Join(root, "control-tools.json")
		os.WriteFile(catalog, []byte(body), 0600)
		script := filepath.Join(root, "control-actions.json")
		os.WriteFile(script, []byte(`[{"tool":"get_env","args":{}},{"tool":"set_env","args":{"key":"APP_MODE","value":"ok"}},{"tool":"submit","args":{}}]`), 0600)
		a := []string{"-m", "korix_adapter.control_package", "--catalog", catalog, "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--destination", filepath.Join(project, "agent")}
		if variant == "control-negative" {
			a = append(a, "--negative")
		} else {
			a = append(a, "--script", script)
		}
		if variant == "control-demo" {
			a[1] = "korix_adapter.demo_package"
		}
		command := osexec.Command("python3", a...)
		if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
			command.Args = append(command.Args, "--validate-retry", "--max-attempts", "2", "--http-contract", `{"path":"/","status":200}`)
			if variant == "stratus-broker-driver" {
				command.Args = append(command.Args, "--actual-driver")
			}
		}
		command.Dir = filepath.Join("..", "..", "agents")
		if b, e := command.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	stratusPackaged := strings.HasPrefix(variant, "stratus-broker") && os.Getenv("KORIX_STRATUS_WHEELS") != ""
	if strings.HasPrefix(variant, "native-broker") || stratusPackaged {
		os.RemoveAll(filepath.Join(project, "agent"))
		code, body, errs := do("agent-catalog", path)
		if code != 0 {
			t.Fatal(code, errs)
		}
		catalogPath := filepath.Join(root, "native-tools.json")
		os.WriteFile(catalogPath, []byte(body), 0600)
		command := osexec.Command("python3", "-m", "korix_adapter.native_package", "--catalog", catalogPath, "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--destination", filepath.Join(project, "agent"))
		if stratusPackaged {
			command = osexec.Command("python3", "-m", "korix_adapter.stratus_package", "--catalog", catalogPath, "--source", os.Getenv("KORIX_STRATUS_SOURCE"), "--wheels", os.Getenv("KORIX_STRATUS_WHEELS"), "--base", "python@sha256:623674a14ef93d052bb9b0de4dbf5f28eb578a35263838941cc8aa43213c1487", "--destination", filepath.Join(project, "agent"))
		}
		if variant == "stratus-broker-diagnosis" {
			command.Args = append(command.Args, "--workflow", "--thresholds", `{"cpu_percent":100}`, "--http-contract", `{"path":"/","status":200}`)
		}
		if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
			command.Args = append(command.Args, "--validate-retry", "--max-attempts", "2", "--http-contract", `{"path":"/","status":200}`)
			if variant == "stratus-broker-driver" {
				command.Args = append(command.Args, "--actual-driver")
			}
		}
		command.Dir = filepath.Join("..", "..", "agents")
		if b, e := command.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	allowance := filepath.Join(root, "allowance.json")
	os.WriteFile(allowance, []byte(`{"max_usd":1,"max_calls":10,"max_tokens":150000,"max_steps":100,"max_seconds":120}`), 0600)
	appID := "sha256:" + strings.Repeat("a", 64)
	agentID := "sha256:" + strings.Repeat("b", 64)
	var mu sync.Mutex
	env := []string{}
	currentID := ""
	running := true
	builds := 0
	starts := 0
	internal := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !running {
			w.WriteHeader(503)
			return
		}
		if r.URL.Path == "/preserved" {
			for _, v := range env {
				if v == "APP_MODE=damaging" {
					w.WriteHeader(503)
					return
				}
			}
			w.Write([]byte("preserved"))
			return
		}
		for _, v := range env {
			if v == "APP_MODE=broken" || (variant == "stratus-broker-validate" || variant == "stratus-broker-driver") && v == "APP_MODE=wrong" {
				w.WriteHeader(503)
				return
			}
		}
		w.Write([]byte("ok"))
	}))
	defer server.Close()
	exec := func(c context.Context, a ...string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		joined := strings.Join(a, " ")
		switch {
		case variant == "cleanup" && a[0] == "ps":
			return "", fmt.Errorf("cleanup unavailable")
		case a[0] == "build":
			if strings.HasPrefix(variant, "app-build") && strings.Contains(joined, "korix-app:") {
				data, err := os.ReadFile(filepath.Join(a[len(a)-1], "Dockerfile"))
				if err != nil || string(data) != "FROM scratch\n" || a[len(a)-1] == filepath.Join(project, "app") {
					return "", fmt.Errorf("app snapshot not immutable copy")
				}
			}

			if strings.HasPrefix(variant, "opencode-broker") {
				snapshot := a[len(a)-1]
				expectedRoot := filepath.Join(project, "agent")
				files := []string{}
				err := filepath.WalkDir(expectedRoot, func(path string, d os.DirEntry, err error) error {
					if err != nil {
						return err
					}
					if !d.IsDir() {
						rel, err := filepath.Rel(expectedRoot, path)
						if err != nil {
							return err
						}
						files = append(files, filepath.ToSlash(rel))
					}
					return nil
				})
				if err != nil {
					return "", err
				}
				plan, err := sourceprep.PrepareProject(c, expectedRoot, sourceprep.ProjectSpec{Files: files})
				if err != nil {
					return "", err
				}
				if err = sourceprep.VerifyProjectContext(c, snapshot, plan); err != nil {
					return "", err
				}
				dockerfile, err := os.ReadFile(filepath.Join(snapshot, "Dockerfile"))
				if err != nil {
					return "", err
				}
				vendorRecipe := "RUN python3 -m korix_adapter.opencode_vendor"
				if geminiBridge {
					vendorRecipe = "RUN python3 -m korix_adapter.gemini_vendor"
				}
				if codexBridge {
					vendorRecipe = "RUN python3 -m korix_adapter.codex_vendor"
				}
				if copilotBridge {
					vendorRecipe = "RUN python3 -m korix_adapter.copilot_vendor"
				}
				if !strings.Contains(string(dockerfile), vendorRecipe) {
					return "", fmt.Errorf("missing fixed build recipe")
				}
			}
			builds++
			if variant == "prep-failure" {
				return "", fmt.Errorf("build failed after partial resources")
			}
			return "", nil
		case a[0] == "kill":
			running = false
			return "", nil
		case a[0] == "start" || a[0] == "restart":
			running = true
			return "", nil
		case a[0] == "run":
			running = true
			env = nil
			for i, v := range a {
				if v == "-e" {
					env = append(env, a[i+1])
				}
			}
			return "container", nil
		case a[0] == "port":
			return strings.TrimPrefix(server.URL, "http://"), nil
		case a[0] == "inspect":
			b, _ := json.Marshal(map[string]any{"Config": map[string]any{"Env": env}, "State": map[string]any{"Running": running, "Status": func() string {
				if running {
					return "running"
				}
				return "exited"
			}(), "ExitCode": func() int {
				if running {
					return 0
				}
				return 137
			}()}})
			return "[" + string(b) + "]", nil
		case a[0] == "network" && a[1] == "create":
			if strings.Contains(joined, "--internal") {
				internal++
			}
			return "net", nil
		case a[0] == "network" && a[1] == "inspect":
			if variant == "external-network" {
				return `{"internal":false}`, nil
			}
			return fmt.Sprintf(`{"labels":{"korix.run":%q,"korix.managed":"true","korix.role":"network"},"driver":"bridge","scope":"local","internal":true,"attachable":false,"ingress":false,"ipv6":false,"options":{},"ipam_driver":"default","ipam_options":{}}`, currentID), nil
		case a[0] == "image" && a[1] == "inspect":
			if a[3] == `{{json .Config.Volumes}}` {
				if variant == "declared-volume" || variant == "app-build-volume" {
					return `{"/data":{}}`, nil
				}
				return "null", nil
			}
			if strings.Contains(a[4], "agent") || a[4] == agentID {
				return agentID, nil
			}
			return appID, nil
		case a[0] == "stats":
			return `{"id":"` + strings.Repeat("a", 64) + `","cpu":"12.5%","memory":"2MiB / 256MiB","pids":"3"}`, nil
		case a[0] == "container" && a[1] == "inspect":
			switch a[3] {
			case dockercli.MetricsInspectFormat:
				return fmt.Sprintf(`{"id":%q,"labels":{"korix.run":%q,"korix.managed":"true","korix.role":"app"},"memory":268435456,"nano_cpus":0,"pids_limit":0,"running":true}`, strings.Repeat("a", 64), currentID), nil
			case "{{.Image}}":
				if variant == "image-drift" && strings.HasSuffix(currentID, "002") {
					return agentID, nil
				}
				if strings.HasPrefix(a[4], "korix-agent-") {
					return agentID, nil
				}
				return appID, nil
			case `{{json .Mounts}}`:
				if variant == "mount" {
					return `[{"Type":"volume"}]`, nil
				}
				return "[]", nil
			case dockerbackend.RunningStateFormat:
				return fmt.Sprintf(`{"running":%t}`, running), nil
			case dockercli.ResetConfigFormat:
				if variant == "config-drift" && strings.HasSuffix(currentID, "002") {
					env = append(env, "DRIFT=yes")
				}
				b, _ := json.Marshal(map[string]any{"image": appID, "labels": dockercli.Labels(currentID, "app"), "env": env, "entrypoint": []string{"/app"}, "cmd": []string{}, "user": "", "workdir": "/"})
				return string(b), nil
			case dockercli.InvariantFormat:
				if variant == "weak-isolation" {
					return fmt.Sprintf(`{"image":%q,"memory":268435456,"nano_cpus":0,"pids":null,"readonly":false,"privileged":false,"network_mode":%q,"cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, appID, "korix-net-"+currentID), nil
				}
				return fmt.Sprintf(`{"image":%q,"memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":%q,"cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, appID, "korix-net-"+currentID), nil
			}
			return "", fmt.Errorf("unexpected container inspect %v", a)
		}
		return "", nil
	}
	var providerCalls atomic.Int32
	var catalog string
	oldBroker := newBroker
	defer func() { newBroker = oldBroker }()
	if strings.HasPrefix(variant, "opencode-broker") || strings.HasPrefix(variant, "mini-sre-broker") || (strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker")) {
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			number := providerCalls.Add(1)
			if variant == "native-broker-workload" || variant == "stratus-broker-workload" || variant == "mini-sre-broker-workload" {
				time.Sleep(1100 * time.Millisecond)
			}
			tool, args := "submit", "{}"
			if number == 2 {
				tool, args = "set_env", `{"key":"APP_MODE","value":"ok"}`
				if strings.HasSuffix(variant, "-crash") {
					tool, args = "restart_app", "{}"
				}
			}
			if variant == "native-broker-preserve" || variant == "stratus-broker-preserve" || variant == "mini-sre-broker-preserve" {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), "/preserved") || strings.Contains(string(body), "preserved") {
					t.Error("private preservation oracle leaked")
				}
				if number == 1 {
					tool, args = "set_env", `{"key":"APP_MODE","value":"damaging"}`
				} else if number == 3 {
					tool, args = "set_env", `{"key":"APP_MODE","value":"ok"}`
				} else {
					tool, args = "submit", "{}"
				}
			}
			if variant == "opencode-broker-logs" || variant == "mini-sre-broker-logs" || (variant == "native-broker-logs" || variant == "stratus-broker-logs") {
				body, _ := io.ReadAll(r.Body)
				if variant == "mini-sre-broker-logs" {
					var outer struct{ Messages []llmbroker.Message }
					var session struct{ Messages []llmbroker.Message }
					if json.Unmarshal(body, &outer) != nil || len(outer.Messages) != 1 || json.Unmarshal([]byte(outer.Messages[0].Content), &session) != nil {
						t.Error("invalid complete upstream session")
						return
					}
					body, _ = json.Marshal(session.Messages)
				}
				if codexBridge {
					// Codex preserves multipart output in a labelled JSON envelope.
					// Inspect decoded observed content, not incidental escape depth.
					var outer struct{ Messages []llmbroker.Message }
					if json.Unmarshal(body, &outer) != nil {
						t.Fatal("invalid broker request")
					}
					var decoded []string
					for _, m := range outer.Messages {
						if m.Role == "tool" {
							var envelope struct {
								Parts []struct {
									Text string `json:"text"`
								} `json:"client_output_parts"`
							}
							if json.Unmarshal([]byte(m.Content), &envelope) != nil {
								t.Fatal("invalid complete Codex result")
							}
							for _, part := range envelope.Parts {
								decoded = append(decoded, part.Text)
							}
						}
					}
					body = []byte(strings.ReplaceAll(strings.Join(decoded, "\n"), `"`, `\"`))
				}

				if strings.Contains(string(body), "private-password") {
					t.Error("credential leaked from logs")
				}
				if number == 1 {
					tool, args = "app_status", "{}"
				} else if number == 2 {
					tool, args = "app_metrics", "{}"
				} else if number == 4 {
					tool, args = "logs", "{}"
				} else if number == 5 {
					tool, args = "set_env", `{"key":"APP_MODE","value":"ok"}`
				} else {
					tool, args = "submit", "{}"
				}
				if number == 2 && !strings.Contains(string(body), `\"running\":true`) {
					t.Error("actual status observation missing")
				}
				if number == 3 && !strings.Contains(string(body), "cpu_percent") {
					t.Error("actual numeric metrics observation missing")
				}
				if number == 5 && !strings.Contains(string(body), "untrusted observation") {
					t.Error("actual log observation missing")
				}
			}
			if variant == "opencode-broker-diagnosis" || variant == "mini-sre-broker-diagnosis" || (variant == "native-broker-diagnosis" || variant == "stratus-broker-diagnosis") {
				body, _ := io.ReadAll(r.Body)
				if number == 4 && strings.Contains(string(body), "wrong-candidate") {
					t.Error("previous diagnosis leaked into fresh client")
				}
				if number <= 4 && strings.Contains(string(body), "private-authored-cause") {
					t.Error("expected diagnosis leaked")
				}
				switch number {
				case 1:
					tool, args = "submit_diagnosis", `{"component":"app","cause":"wrong-candidate"}`
				case 4:
					tool, args = "submit_diagnosis", `{"component":"app","cause":"private-authored-cause"}`
				case 2, 5:
					tool, args = "set_env", `{"key":"APP_MODE","value":"ok"}`
				default:
					tool, args = "submit", "{}"
				}
			}
			if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
				body, _ := io.ReadAll(r.Body)
				if number < 1 || number > 7 {
					t.Error("unexpected inference", number)
				}
				if variant == "stratus-broker-driver" && (number == 3 || number == 6) {
					var wire struct {
						Messages []llmbroker.Message `json:"messages"`
					}
					if json.Unmarshal(body, &wire) != nil || len(wire.Messages) != 2 || wire.Messages[0].Role != "system" || wire.Messages[0].Content != "Mitigate only the declared Docker tools. No Kubernetes, shell or hidden evaluator." || wire.Messages[1].Role != "user" {
						t.Error("actual driver initial roles changed", string(body))
					}
				}
				if number == 1 && strings.Contains(string(body), "private-authored-cause") {
					t.Error("hidden diagnosis leaked")
				}
				switch number {
				case 1:
					tool, args = "submit_diagnosis", `{"component":"app","cause":"private-authored-cause"}`
				case 3:
					tool, args = "set_env", `{"key":"APP_MODE","value":"wrong"}`
				case 6:
					tool, args = "set_env", `{"key":"APP_MODE","value":"ok"}`
				default:
					tool, args = "submit", "{}"
				}
				if number == 2 || number == 5 {
					json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: "Full model authored summary"}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}})
					return
				}
			}
			if variant == "mini-sre-broker-unknown" {
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: "```bash\nkorix-tool submit {}\n```"}}}})
				return
			}
			if strings.HasPrefix(variant, "mini-sre-broker") {
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: "```bash\nkorix-tool " + tool + " " + args + "\n```"}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}})
				return
			}
			if variant == "opencode-broker-unknown" || (variant == "native-broker-unknown" || variant == "stratus-broker-unknown" || variant == "mini-sre-broker-unknown") {

				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: "unknown", Type: "function", Function: llmbroker.FunctionCall{Name: "submit", Arguments: "{}"}}}}}}})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: fmt.Sprint(number), Type: "function", Function: llmbroker.FunctionCall{Name: tool, Arguments: args}}}}}}, "usage": map[string]any{"cost": 0.0001, "prompt_tokens": 10, "completion_tokens": 5}})
		}))
		defer provider.Close()
		newBroker = func(c llmbroker.Config) (gateway.Broker, error) {
			c.Endpoint = provider.URL
			c.AllowLoopbackHTTP = true
			if geminiBridge {
				c.ExtendedNative = true
			}
			return llmbroker.New(c)
		}
		parsed, err := scenario.Parse(strings.NewReader(yml))
		if err != nil {
			t.Fatal(err)
		}
		tools, err := llmbroker.MCPTools(parsed.Agent.Tools)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(tools)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(variant, "opencode-broker") {
			packaged, err := os.ReadFile(filepath.Join(root, "packaged-tools.json"))
			if err != nil {
				t.Fatal(err)
			}
			var expected, actual any
			if json.Unmarshal(packaged, &expected) != nil || json.Unmarshal(raw, &actual) != nil {
				t.Fatal("invalid catalog JSON")
			}
			left, _ := json.Marshal(expected)
			right, _ := json.Marshal(actual)
			if !bytes.Equal(left, right) {
				t.Fatal("packaged native catalog differs from runtime broker inventory")
			}
		}
		catalog = filepath.Join(root, "tools.json")
		if err = os.WriteFile(catalog, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	oldB, oldS, oldE, oldP := newAgentBackend, agentStart, agentExec, statelessDockerExec
	defer func() { newAgentBackend, agentStart, agentExec, statelessDockerExec = oldB, oldS, oldE, oldP }()
	statelessDockerExec = exec
	newAgentBackend = func(id, p string) agentBackend {
		mu.Lock()
		currentID = id
		if variant == "app-build-drift" && strings.HasSuffix(id, "002") {
			os.WriteFile(filepath.Join(project, "app", "Dockerfile"), []byte("FROM scratch\n# changed\n"), 0600)
		}
		if variant == "source-drift" && strings.HasSuffix(id, "002") {
			os.WriteFile(filepath.Join(project, "agent", "Dockerfile"), []byte("FROM scratch\n# changed\n"), 0600)
		}
		mu.Unlock()
		return &dockerbackend.Backend{RunID: id, ProjectDir: p, Exec: exec, Poll: time.Millisecond, ServiceLogReader: func(context.Context, string) (string, bool, error) {
			return "untrusted observation password=private-password", false, nil
		}}
	}
	fixture := newClientFixture(t)
	agentStart = func(c context.Context, a ...string) (dockercli.Proc, error) {
		starts++
		attempt := starts
		rr, rw := io.Pipe()
		sr, sw := io.Pipe()
		proc := &pipeProc{in: sw, out: rr, agentIn: sr, agentW: rw, done: make(chan struct{})}
		if variant == "codex" || variant == "copilot" || variant == "opencode" || variant == "gemini" || strings.HasPrefix(variant, "opencode-broker") || strings.HasPrefix(variant, "mini-sre-broker") || strings.HasPrefix(variant, "control-") || (strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker")) {
			script := "client-probes/codex_mcp_probe.py"
			if variant == "copilot" {
				script = "client-probes/copilot_mcp_probe.py"
			}
			if variant == "opencode" {
				script = "client-probes/opencode_mcp_probe.py"
			}
			if variant == "gemini" {
				script = "client-probes/gemini_mcp_probe.py"
			}
			cmd := osexec.CommandContext(c, "python3", "-c", "import os,runpy,sys;os.setsid();runpy.run_path(sys.argv[1],run_name='__main__')", script)
			if strings.HasPrefix(variant, "opencode-broker") || strings.HasPrefix(variant, "mini-sre-broker") || (strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker")) {
				if !strings.Contains(strings.Join(a, " "), "-e KORIX_MODEL_MAX_TOKENS=1024") || !strings.Contains(strings.Join(a, " "), "--network none") {
					t.Fatal("hardened real Docker argv/cap missing", a)
				}
				cmd = osexec.CommandContext(c, "python3", "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--opencode-catalog", catalog, "--opencode-max-tokens", "1024", "--", "python3", "-m", "korix_adapter.opencode_client", "--binary", os.Getenv("KORIX_OPENCODE_BINARY"), "--catalog", catalog, "--timeout", "15")
			}
			if geminiBridge {
				cmd = osexec.CommandContext(c, "python3", "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--gemini-catalog", catalog, "--opencode-max-tokens", "1024", "--controller-generation", "--", "python3", "-m", "korix_adapter.gemini_client", "--package", os.Getenv("KORIX_GEMINI_PACKAGE"), "--node", "/usr/bin/node", "--catalog", catalog, "--timeout", "15", "--controller-generation")
			}

			if codexBridge {
				cmd = osexec.CommandContext(c, "python3", "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--codex-catalog", catalog, "--opencode-max-tokens", "1024", "--controller-generation", "--", "python3", "-m", "korix_adapter.codex_client", "--binary", os.Getenv("KORIX_CODEX_BINARY"), "--catalog", catalog, "--timeout", "15", "--controller-generation")
			}

			if copilotBridge {
				cmd = osexec.CommandContext(c, "python3", "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--copilot-catalog", catalog, "--opencode-max-tokens", "1024", "--controller-generation", "--", "python3", "-m", "korix_adapter.copilot_client", "--binary", os.Getenv("KORIX_COPILOT_BINARY"), "--catalog", catalog, "--timeout", "15", "--controller-generation")
			}

			if strings.HasPrefix(variant, "mini-sre-broker") {
				cmd = osexec.CommandContext(c, "python3", "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/mini_sre_scoped_probe.py',run_name='__main__')")
			}
			cmd.Dir = filepath.Join("..", "..", "agents")
			if miniPackaged {
				python := os.Getenv("KORIX_MINI_PYTHON")
				if python == "" {
					python = "python3"
				}
				cmd = osexec.CommandContext(c, python, "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--", python, "mini_entry.py", "--catalog", "tools.json")
				cmd.Dir = filepath.Join(project, "agent")
				if variant == "mini-sre-broker-observe" {
					cmd.Args = append(cmd.Args, "--observe", "--http-contract", "http-contract.json")
				}
			}
			if strings.HasPrefix(variant, "control-") {
				a := []string{"-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--", "python3", "-m", "korix_adapter.control", "--catalog", "tools.json"}
				if variant == "control-negative" {
					a = append(a, "--autosubmit-negative")
				} else {
					a = append(a, "--script", "actions.json")
				}
				cmd = osexec.CommandContext(c, "python3", a...)
				cmd.Dir = filepath.Join(project, "agent")
			}

			if variant == "control-demo" {
				triggers := filepath.Join(root, fmt.Sprintf("demo-triggers-%d", attempt))
				if err := os.Mkdir(triggers, 0700); err != nil {
					t.Fatal(err)
				}
				code := `import os,json,sys,signal
os.setsid()
def stop(signum,frame):raise SystemExit(128+signum)
signal.signal(signal.SIGTERM,stop)
from pathlib import Path
from korix_adapter.control import controller,load_bounded,validate_script
from korix_adapter.demo import run
from korix_adapter.supervisor import Supervisor
from korix_adapter.channel import Channel
import tempfile,threading
with tempfile.TemporaryDirectory() as d:
 supervisor=Supervisor(Channel(sys.stdin,sys.stdout),d)
 threading.Thread(target=supervisor.serve,daemon=True).start()
 try:
  with controller(supervisor.path) as channel:
   actions=validate_script(load_bounded('actions.json'),load_bounded('tools.json'))
   result=run(channel,actions,sys.argv[1],on_wait=lambda i:(Path(sys.argv[1])/'next').touch(mode=0o600))
 finally:supervisor.close()
print(json.dumps(result),file=sys.stderr)`
				cmd = osexec.CommandContext(c, "python3", "-c", code, triggers)
				cmd.Dir = filepath.Join(project, "agent")
			}
			if strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker") {
				cmd = osexec.CommandContext(c, "python3", "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--", "python3", "-m", "korix_adapter.native", "--catalog", "tools.json", "--max-steps", "8", "--max-seconds", "15")
				cmd.Dir = filepath.Join(project, "agent")
			}

			if strings.HasPrefix(variant, "stratus-broker") {
				python := os.Getenv("KORIX_STRATUS_PYTHON")
				cmd = osexec.CommandContext(c, python, "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--", python, "-m", "korix_adapter.stratus", "--catalog", catalog, "--source", os.Getenv("KORIX_STRATUS_SOURCE"), "--max-steps", "8")
				cmd.Dir = filepath.Join("..", "..", "agents")
				if stratusPackaged {
					cmd = osexec.CommandContext(c, python, "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--", python, "-m", "korix_adapter.stratus", "--catalog", "tools.json", "--source", "upstream", "--max-steps", "8")
					cmd.Dir = filepath.Join(project, "agent")
				}
			}
			if variant == "stratus-broker-diagnosis" {
				for i, v := range cmd.Args {
					if v == "korix_adapter.stratus" {
						cmd.Args[i] = "korix_adapter.stratus_workflow"
					}
				}
				httpContract := filepath.Join(root, "stratus-http-contract.json")
				if err := os.WriteFile(httpContract, []byte(`{"path":"/","status":200}`), 0600); err != nil {
					t.Fatal(err)
				}
				cmd.Args = append(cmd.Args, "--max-seconds", "15", "--http-contract", httpContract)
			}
			if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
				for i, v := range cmd.Args {
					if v == "korix_adapter.stratus" {
						cmd.Args[i] = "korix_adapter.stratus_validate"
						if variant == "stratus-broker-driver" {
							cmd.Args[i] = "korix_adapter.stratus_driver"
						}
					}
				}
				contract := filepath.Join(root, "validate-http.json")
				if err := os.WriteFile(contract, []byte(`{"path":"/","status":200}`), 0600); err != nil {
					t.Fatal(err)
				}
				cmd.Args = append(cmd.Args, "--max-seconds", "15", "--max-attempts", "2", "--http-contract", contract)
			}
			cmd.Env = append(os.Environ(), "KORIX_NATIVE_ENVELOPE=full-client", "KORIX_TEST_REAL_CONTROLLER=1", "KORIX_OPENCODE_FIXED_TITLE=1", "PYTHONDONTWRITEBYTECODE=1")
			if miniPackaged {
				cmd.Env = append(cmd.Env, "PYTHONDONTWRITEBYTECODE=1", "KORIX_MINI_SRE_SOURCE="+filepath.Join(project, "agent", "upstream"))
			}

			if strings.HasPrefix(variant, "opencode-broker") || strings.HasPrefix(variant, "mini-sre-broker") || (strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker")) {
				cmd.Env = append(cmd.Env, "KORIX_TASK=Repair with scoped tools then submit.", "KORIX_MODEL_MAX_TOKENS=1024")
			}
			if attempt == 2 {
				cmd.Env = append(cmd.Env, "KORIX_TEST_CODEX_REPAIR=1", "KORIX_TEST_COPILOT_REPAIR=1", "KORIX_TEST_OPENCODE_REPAIR=1", "KORIX_TEST_GEMINI_REPAIR=1")
			}
			cmd.Stdin = sr
			cmd.Stdout = rw
			// The attempt owns its process, stderr buffer and completion; its
			// goroutines never read state the next attempt reassigns.
			if _, err := fixture.beginProcess(attempt, proc, cmd); err != nil {
				return nil, err
			}
			return proc, nil
		}
		if _, err := fixture.beginPlain(attempt, proc); err != nil {
			return nil, err
		}
		go func() {
			scan := bufio.NewScanner(sr)
			ask := func(tool string, args map[string]string) {
				b, _ := json.Marshal(gateway.Request{Tool: tool, Args: args})
				rw.Write(append(b, '\n'))
				scan.Scan()
			}
			if attempt == 2 {
				ask("set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
			}
			ask("submit", nil)
		}()
		return proc, nil
	}
	agentExec = func(c context.Context, a ...string) (string, error) {
		if a[0] == "container" {
			return agentID, nil
		}
		// Idempotent, bounded cleanup of the current attempt: closes its fake
		// pipe ends, signals only its own process group and awaits its exit
		// without an unbounded join. Failures are returned, never ignored.
		if at := fixture.current(); at != nil {
			return "", at.cleanup(c)
		}
		return "", nil
	}
	output := filepath.Join(root, "results")
	code, so, se := do("run", "--project", project, "--out", output, "--experiment", "finite", "--experiment-budget", allowance, "--attempts", "2", path)
	// Every assertion after the run reports each attempt's safe diagnostics
	// (bounded stderr tail, wait result, cleanup outcome).
	fail := func(args ...any) {
		t.Helper()
		t.Fatal(append(args, "\nclient attempts:\n"+fixture.diagnostics())...)
	}
	failf := func(format string, args ...any) {
		t.Helper()
		t.Fatalf(format+"\nclient attempts:\n%s", append(args, fixture.diagnostics())...)
	}
	if variant == "opencode-broker-unknown" || (variant == "native-broker-unknown" || variant == "stratus-broker-unknown" || variant == "mini-sre-broker-unknown") {
		if code != 3 || starts != 1 || builds != 1 || providerCalls.Load() != 1 {
			failf("unknown billing retried: code%d starts%d builds%d calls%d %s %s", code, starts, builds, providerCalls.Load(), so, se)
		}
		inspectCode, inspection, inspectionErr := do("inspect-experiment", "--out", output)
		if inspectCode != 0 || !strings.Contains(inspection, `"aggregate_provider_reported_usd": null`) || !strings.Contains(inspection, `"complete_recorded_evidence": false`) {
			fail("unknown billing inspection", inspectCode, inspection, inspectionErr)
		}
		statePath := filepath.Join(configRoot, "korix", "repair-experiments", "finite.json")
		raw, err := os.ReadFile(statePath)
		if err != nil {
			fail(err)
		}
		var state struct {
			Closed bool   `json:"closed"`
			Reason string `json:"reason"`
			Calls  int    `json:"calls"`
		}
		if err = json.Unmarshal(raw, &state); err != nil {
			fail(err)
		}
		if !state.Closed || !strings.Contains(state.Reason, "unknown") || state.Calls != 1 {
			fail("unknown billing not durable", string(raw))
		}
		code, _, _ = do("run", "--project", project, "--out", filepath.Join(root, "unknown-retry"), "--experiment", "finite", "--experiment-budget", allowance, "--attempts", "2", path)
		if code != 3 || builds != 1 || starts != 1 || providerCalls.Load() != 1 {
			fail("restart caused unknown-billing effects")
		}
		return
	}
	if variant == "control-negative" {
		if code != 1 || starts != 2 || builds != 1 || providerCalls.Load() != 0 {
			fail("negative control execution", code, starts, so, se)
		}
		code, view, errs := do("inspect-experiment", "--out", output)
		if code != 0 || !strings.Contains(view, `"stop": "attempt_limit"`) || !strings.Contains(view, `"recorded_passed": false`) || !strings.Contains(view, `"complete_recorded_evidence": true`) {
			fail(code, view, errs)
		}
		return
	}
	if variant != "control-repair" && variant != "control-demo" && variant != "pass" && variant != "incident-config" && variant != "incident-app-build" && variant != "app-build" && variant != "codex" && variant != "copilot" && variant != "gemini" && variant != "opencode" && variant != "opencode-broker" && variant != "opencode-broker-diagnosis" && variant != "opencode-broker-logs" && variant != "opencode-broker-crash" && !strings.HasPrefix(variant, "mini-sre-broker") && !(strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker")) {
		if code != 3 || starts > 1 {
			failf("unverified state did not stop: %s code %d starts %d %s %s", variant, code, starts, so, se)
		}
		return
	}
	if code != 0 {

		failf("code %d stdout %s stderr %s calls%d", code, so, se, providerCalls.Load())
	}
	raw, err := os.ReadFile(filepath.Join(output, "experiment.json"))
	if err != nil {
		fail(err)
	}
	expected := 2
	if variant == "control-repair" || variant == "control-demo" || (variant == "stratus-broker-validate" || variant == "stratus-broker-driver") {
		expected = 1
	}
	wantBuilds := 1
	if variant == "app-build" || variant == "incident-app-build" {
		wantBuilds = 2
	}
	if !strings.Contains(string(raw), `"verified_repair"`) || builds != wantBuilds || starts != expected || internal != expected {
		failf("%s builds=%d starts=%d internal=%d", raw, builds, starts, internal)
	}
	ids := []string{"finite-a001"}
	if expected == 2 {
		ids = append(ids, "finite-a002")
	}
	for _, id := range ids {
		if _, err := os.Stat(filepath.Join(output, id, "stateless-reset-private.json")); err != nil {
			fail(err)
		}
	}
	if strings.HasPrefix(variant, "opencode-broker") || strings.HasPrefix(variant, "mini-sre-broker") || (strings.HasPrefix(variant, "native-broker") || strings.HasPrefix(variant, "stratus-broker")) {
		if providerCalls.Load() != func() int32 {
			if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
				return 7
			}
			if variant == "native-broker-preserve" || variant == "stratus-broker-preserve" || variant == "mini-sre-broker-preserve" {
				return 4
			}
			if variant == "opencode-broker-logs" || variant == "mini-sre-broker-logs" || (variant == "native-broker-logs" || variant == "stratus-broker-logs") {
				return 6
			}
			if variant == "opencode-broker-diagnosis" || variant == "mini-sre-broker-diagnosis" || (variant == "native-broker-diagnosis" || variant == "stratus-broker-diagnosis") {
				return 6
			}
			return 3
		}() {
			fail("budgeted provider calls", providerCalls.Load())
		}
		for number, id := range ids {
			usage, err := os.ReadFile(filepath.Join(output, id, "model-usage.json"))
			if err != nil {
				fail(err)
			}
			var v llmbroker.Usage
			if err = json.Unmarshal(usage, &v); err != nil {
				fail(err)
			}
			if v.Calls != func() int {
				if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
					return 7
				}
				if variant == "native-broker-preserve" || variant == "stratus-broker-preserve" || variant == "mini-sre-broker-preserve" {
					return 2
				}
				if variant == "opencode-broker-logs" || variant == "mini-sre-broker-logs" || (variant == "native-broker-logs" || variant == "stratus-broker-logs") {
					return 3
				}
				if variant == "opencode-broker-diagnosis" || variant == "mini-sre-broker-diagnosis" || (variant == "native-broker-diagnosis" || variant == "stratus-broker-diagnosis") {
					return 3
				}
				return number + 1
			}() || !v.CostComplete || !v.TokensComplete {
				failf("missing actual broker usage: %s", usage)
			}
		}
	}
	if strings.HasPrefix(variant, "incident-") || strings.HasSuffix(variant, "-crash") {
		for _, id := range ids {
			evidence, err := os.ReadFile(filepath.Join(output, id, "incident-manifest.json"))
			if err != nil || !strings.Contains(string(evidence), func() string {
				if strings.HasSuffix(variant, "-crash") {
					return "service-process-crash"
				}
				return "config-propagation-invalid"
			}()) || !strings.Contains(string(evidence), func() string {
				if strings.HasSuffix(variant, "-crash") {
					return "Authored process-crash archetype"
				}
				return "Inspired mechanism only"
			}()) {
				fail("incident provenance omitted", string(evidence), err)
			}
		}
	}
	if variant == "native-broker-stability" || variant == "stratus-broker-stability" || variant == "mini-sre-broker-stability" {
		b, e := os.ReadFile(filepath.Join(output, "finite-a002", "result.json"))
		if e != nil {
			fail(e)
		}
		var r runner.Result
		if json.Unmarshal(b, &r) != nil || r.Stability == nil || !r.Stability.Verified || !r.Stability.Passed || r.Stability.Samples != 2 {
			fail("stable repair not verified", string(b))
		}
	}
	if variant == "native-broker-preserve" || variant == "stratus-broker-preserve" || variant == "mini-sre-broker-preserve" {
		for i, id := range ids {
			b, e := os.ReadFile(filepath.Join(output, id, "result.json"))
			if e != nil {
				fail(e)
			}
			var r runner.Result
			if json.Unmarshal(b, &r) != nil || r.Passed != (i == 1) || r.Preservation == nil || r.Preservation.Passed != (i == 1) {
				fail("preservation bypass", string(b))
			}
		}
	}
	if variant == "native-broker-workload" || variant == "stratus-broker-workload" || variant == "mini-sre-broker-workload" {
		for number, id := range ids {
			data, e := os.ReadFile(filepath.Join(output, id, "result.json"))
			if e != nil {
				fail(e)
			}
			var r runner.Result
			if json.Unmarshal(data, &r) != nil || r.BaselineWorkload == nil || !r.BaselineWorkload.Passed || r.BaselineWorkload.Requests != 2 || r.RepairWorkload == nil || r.RepairWorkload.Passed != (number == 1) || r.RepairWorkload.Requests != 2 || r.DuringWorkload == nil || !r.DuringWorkload.Verified || !r.DuringWorkload.Stopped || r.DuringWorkload.Failed < 1 {
				fail("fresh read-only workload not independently verified", string(data))
			}
		}
	}
	inspectionCode, inspection, inspectionErr := do("inspect-experiment", "--out", output)
	if inspectionCode != 0 || !strings.Contains(inspection, `"complete_recorded_evidence": true`) || strings.Contains(inspection, "APP_MODE") {
		fail("experiment summary unavailable or private", inspectionCode, inspection, inspectionErr)
	}
	if !strings.Contains(inspection, `"independent_grade"`) || !strings.Contains(inspection, `"injections_applied": 1`) || !strings.Contains(inspection, `"weighted_score": 100`) {
		fail("independent grade summary omitted", inspection)
	}
	if (variant == "opencode-broker" || variant == "mini-sre-broker") && (!strings.Contains(inspection, `"aggregate_model_calls": 3`) || !strings.Contains(inspection, `"aggregate_tokens": 45`)) {
		fail("provider usage omitted", inspection)
	}
	if variant == "opencode-broker-logs" || variant == "mini-sre-broker-logs" || (variant == "native-broker-logs" || variant == "stratus-broker-logs") {
		if !strings.Contains(inspection, `"aggregate_model_calls": 6`) || !strings.Contains(inspection, `"aggregate_tokens": 90`) {
			fail("observation variant accounting omitted", inspection)
		}
	}
	if variant == "opencode-broker-diagnosis" || variant == "mini-sre-broker-diagnosis" || (variant == "native-broker-diagnosis" || variant == "stratus-broker-diagnosis") {
		if !strings.Contains(inspection, `"diagnosis_submitted": true`) || !strings.Contains(inspection, `"current": "submitted"`) || !strings.Contains(inspection, `"aggregate_model_calls": 6`) || !strings.Contains(inspection, `"aggregate_tokens": 90`) {
			fail("diagnosis usage missing", inspection)
		}
		for index, id := range ids {
			data, _ := os.ReadFile(filepath.Join(output, id, "result.json"))
			var result struct {
				Passed       bool
				RepairPassed *bool `json:"repair_passed"`
				Diagnosis    struct{ Passed bool }
			}
			if err := json.Unmarshal(data, &result); err != nil || result.Passed != (index == 1) || result.RepairPassed == nil || !*result.RepairPassed || result.Diagnosis.Passed != (index == 1) {
				fail("diagnosis not independently graded", string(data), err)
			}
		}
		if strings.Contains(inspection, "private-authored-cause") || strings.Contains(inspection, "wrong-candidate") {
			fail("private diagnosis exposed", inspection)
		}
	}
	if variant == "opencode-broker-logs" && (!strings.Contains(inspection, `"aggregate_model_calls": 6`) || !strings.Contains(inspection, `"aggregate_tokens": 90`)) {
		fail("logs usage omitted", inspection)
	}
	if variant == "stratus-broker-validate" || variant == "stratus-broker-driver" {
		if !strings.Contains(inspection, `"aggregate_model_calls": 7`) || !strings.Contains(inspection, `"aggregate_tokens": 105`) || !strings.Contains(inspection, `"diagnosis_submitted": true`) {
			fail("summaries and retries unaccounted", inspection)
		}
	}
	// Same stable identity cannot rebuild or retry with a new report directory.
	code, _, _ = do("run", "--project", project, "--out", filepath.Join(root, "results-2"), "--experiment", "finite", "--experiment-budget", allowance, "--attempts", "2", path)
	if code != 3 || builds != wantBuilds || starts != expected {
		fail("reused identity caused effects", code, builds, starts)
	}
}
