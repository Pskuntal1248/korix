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

// Actual dependency-free reference loop -> Python supervisor -> Go gateway/
// broker -> fake provider, and native actions through the same gateway.
// No paid provider, Docker or vendor-client compatibility claim.
func TestNativeReferenceUsesRealBrokerAndGateway(t *testing.T) {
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
		tool := "get_env"
		args := "{}"
		if number == 2 {
			tool = "set_env"
			args = `{"key":"MODE","value":"fixed"}`
		} else if number == 3 {
			tool = "submit"
		}
		if number > 1 {
			messages := req["messages"].([]any)
			if len(messages) != int(number*2-1) {
				t.Error("paired full native history missing")
			}
		}
		payload := map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": fmt.Sprint(number), "type": "function", "function": map[string]any{"name": tool, "arguments": args}}}}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}}
		json.NewEncoder(w).Encode(payload)

	}))
	defer provider.Close()
	broker, err := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "KORIX_FAKE_KEY", Endpoint: provider.URL, Model: "fake-fixed-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 100, ToolNames: []string{"get_env", "set_env", "submit"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	budget, err := experiment.OpenPersistedLedger("chat-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 3, MaxTokens: 10000, MaxSteps: 20, MaxSeconds: 30}, time.Now(), filepath.Join(dir, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	broker.SetExperimentLedger(budget, "attempt-1")
	tools, err := llmbroker.MCPTools([]string{"get_env", "set_env", "submit"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(tools)
	catalog := filepath.Join(dir, "tools.json")
	os.WriteFile(catalog, raw, 0600)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-m", "korix_adapter.native", "--catalog", catalog, "--max-steps", "5")
	cmd.Env = append(os.Environ(), "KORIX_TASK=Repair the broken application with scoped tools; submit when finished.")
	cmd.Dir = filepath.Join("..", "..", "agents")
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
	policy, err := gateway.NewPolicy([]string{"llm", "get_env", "set_env", "submit"}, nil, gateway.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	app := &mcpEnv{value: "broken"}
	server := &gateway.Server{Policy: policy, Broker: broker, Ledger: budget, Exec: app, VisibleEnv: map[string]bool{"MODE": true}}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
	if err = cmd.Wait(); err != nil {
		t.Fatal(err, stderr.String())
	}
	<-done
	if hits.Load() != 3 || app.value != "fixed" || !server.Submitted() || budget.Remaining().MaxCalls != 0 {
		t.Fatal("provider/budget mismatch", hits.Load(), budget.Remaining())
	}
}
