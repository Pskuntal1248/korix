//go:build dockerlive

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

// Real Docker + real native Python graph + local scripted provider. No external
// model, user key or paid requests. Must not be called a model-quality test.
func TestLiveNativeIncidentCLI(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("Docker CLI required; test not verified")
	}
	if out, err := exec.Command("docker", "info").CombinedOutput(); err != nil {
		t.Fatalf("Docker daemon required: %v %s", err, out)
	}
	t.Setenv("KORIX_LIVE_FAKE_ONLY", "synthetic-not-a-provider-key")
	hits := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []llmbroker.Message `json:"messages"`
			Tools    []llmbroker.Tool    `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if len(req.Tools) != 4 {
			t.Error("native schemas missing")
		}
		names := []string{"http_get", "get_env", "set_env", "http_get", "submit"}
		if hits >= len(names) {
			t.Error("unexpected call")
			w.WriteHeader(400)
			return
		}
		args := "{}"
		if hits == 0 || hits == 3 {
			args = `{"path":"/"}`
		}
		if hits == 2 {
			args = `{"key":"APP_MODE","value":"ok"}`
		}
		msg := llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: string(rune('a' + hits)), Type: "function", Function: llmbroker.FunctionCall{Name: names[hits], Arguments: args}}}}
		hits++
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": msg}}, "usage": map[string]any{"cost": 0}})
	}))
	defer provider.Close()
	old := newBroker
	t.Cleanup(func() { newBroker = old })
	newBroker = func(c llmbroker.Config) (gateway.Broker, error) {
		c.Endpoint = provider.URL
		c.KeyFile = ""
		c.KeyEnv = "KORIX_LIVE_FAKE_ONLY"
		c.AllowLoopbackHTTP = true
		return llmbroker.New(c)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "test/incident-library/scenario.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// Max tokens larger for meaningful native JSON; endpoint is overridden above.
	input := strings.Replace(string(data), "maxTokens: 128", "maxTokens: 512", 1)
	dir := t.TempDir()
	scenarioPath := filepath.Join(dir, "scenario.yaml")
	os.WriteFile(scenarioPath, []byte(input), 0600)
	outDir := filepath.Join(root, "korix-results", fmt.Sprintf("native-live-%d", time.Now().UnixNano()))
	t.Logf("Evidence retained at %s", outDir)
	code, stdout, stderr := do("run", "--project", root, "--out", outDir, scenarioPath)
	if code != 0 {
		t.Fatalf("CLI exit%d\n%s\n%s", code, stdout, stderr)
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		Passed          bool   `json:"passed"`
		Scored          bool   `json:"scored"`
		FaultManifested bool   `json:"fault_manifested"`
		CleanupError    string `json:"cleanup_error"`
	}
	if json.Unmarshal(raw, &res) != nil || !res.Passed || !res.Scored || !res.FaultManifested || res.CleanupError != "" {
		t.Fatalf("bad result: %s", raw)
	}
	if hits != 5 {
		t.Fatalf("wanted5 actual native tool cycles got%d", hits)
	}
	audit, _ := os.ReadFile(filepath.Join(outDir, "gateway-audit.log"))
	for _, tool := range []string{"http_get", "get_env", "set_env", "submit"} {
		if !strings.Contains(string(audit), tool) {
			t.Errorf("missing%s", tool)
		}
	}
	// runner already checks scoped leftovers and fails scoring on cleanup errors.
}
