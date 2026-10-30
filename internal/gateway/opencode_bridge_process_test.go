package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

// Actual local HTTP client -> Python bridge/supervisor -> Go gateway/broker ->
// fake HTTP provider, sharing the durable allowance. No paid API or Docker.
func TestOpenCodeBridgeActualClientUsesBudgetedBroker(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	var hits atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		number := hits.Add(1)
		if r.Header.Get("Authorization") != "Bearer fake-controller-only" {
			t.Error("missing fixed controller credential")
		}
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		json.Unmarshal(raw, &req)
		if req["model"] != "fake-fixed-model" {
			t.Error("client altered model")
		}
		tool, args := "submit", "{}"
		if number == 1 {
			tool = "set_env"
			args = `{"key":"MODE","value":"fixed"}`
		}
		payload := map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": fmt.Sprint(number), "type": "function", "function": map[string]any{"name": tool, "arguments": args}}}}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}}
		json.NewEncoder(w).Encode(payload)
	}))
	defer provider.Close()
	broker, err := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "KORIX_FAKE_KEY", Endpoint: provider.URL, Model: "fake-fixed-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 1024, ToolNames: []string{"set_env", "submit"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	budget, err := experiment.OpenPersistedLedger("chat-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 100000, MaxSteps: 20, MaxSeconds: 30}, time.Now(), filepath.Join(dir, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	broker.SetExperimentLedger(budget, "attempt-1")
	tools, err := llmbroker.MCPTools([]string{"set_env", "submit"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(tools)
	catalog := filepath.Join(dir, "tools.json")
	os.WriteFile(catalog, raw, 0600)
	binary := os.Getenv("KORIX_OPENCODE_BINARY")
	if binary == "" {
		t.Skip("pinned OpenCode1.19.5 required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.Command("python3", "-c", "import os,runpy;os.setsid();runpy.run_module('korix_adapter.supervisor',run_name='__main__')", "--timeout", "20", "--opencode-catalog", catalog, "--opencode-max-tokens", "1024", "--", "python3", "-m", "korix_adapter.opencode_client", "--binary", binary, "--catalog", catalog, "--timeout", "15")
	cmd.Dir = filepath.Join("..", "..", "agents")
	cmd.Env = append(os.Environ(), "KORIX_MODEL_MAX_TOKENS=1024", "KORIX_TASK=Use only scoped tools to repair app then submit.")

	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	policy, err := gateway.NewPolicy([]string{"llm", "set_env", "submit"}, nil, gateway.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	app := &mcpEnv{value: "broken"}
	server := &gateway.Server{Policy: policy, Broker: broker, Ledger: budget, Exec: app}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-server.SubmitCh():
		case <-ctx.Done():
		}
		kill := exec.Command("python3", "-c", "import os,signal,sys;\ntry:os.killpg(int(sys.argv[1]),signal.SIGKILL)\nexcept ProcessLookupError:pass", fmt.Sprint(cmd.Process.Pid))
		if err := kill.Run(); err != nil {
			t.Error("client group cleanup failed", err)
		}
		cancel()
	}()
	err = cmd.Wait()
	<-stopped
	if err != nil && !server.Submitted() {
		t.Fatal(err, stderr.String())
	}
	<-done
	if hits.Load() != 2 || budget.Remaining().MaxCalls != 0 || !server.Submitted() || app.value != "fixed" || budget.Remaining().MaxSteps != 16 {
		t.Fatal("provider/budget mismatch", hits.Load(), budget.Remaining())
	}
}
