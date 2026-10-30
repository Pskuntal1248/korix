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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

// Exact upstream mini_sre run_stage/parser/session -> scoped-command port ->
// actual controller broker/gateway. No shell/conductor parity or paid inference.
func TestPinnedMiniSREScopedLoopActualBrokerGateway(t *testing.T) {
	for _, maxCalls := range []int{3, 1, 2} {
		t.Run(fmt.Sprint(maxCalls), func(t *testing.T) { miniSRECase(t, maxCalls) })
	}
}
func miniSRECase(t *testing.T, maxCalls int) {
	if os.Getenv("KORIX_MINI_SRE_SOURCE") == "" {
		t.Skip("optional exact reviewed SREGym source tree required")
	}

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
		var input struct{ Messages []llmbroker.Message }
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Error(err)
			return
		}
		if len(input.Messages) != 1 || !strings.Contains(input.Messages[0].Content, "mini-sre-scoped-command") {
			t.Error("complete labelled upstream session missing")
		}
		command := "korix-tool " + tool + " " + args
		if maxCalls == 2 {
			command = "touch /tmp/korix-must-not-execute-shell"
		}
		payload := map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: "```bash\n" + command + "\n```"}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}}

		json.NewEncoder(w).Encode(payload)

	}))
	defer provider.Close()
	broker, err := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "KORIX_FAKE_KEY", Endpoint: provider.URL, Model: "fake-fixed-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 100, ToolNames: []string{"get_env", "set_env", "submit"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	budget, err := experiment.OpenPersistedLedger("chat-exp", experiment.Budget{MaxUSD: .05, MaxCalls: maxCalls, MaxTokens: 10000, MaxSteps: 20, MaxSeconds: 30}, time.Now(), filepath.Join(dir, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	broker.SetExperimentLedger(budget, "attempt-1")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/mini_sre_scoped_probe.py',run_name='__main__')")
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
	if err = cmd.Wait(); (err != nil) != (maxCalls != 3) {
		t.Fatal(err, stderr.String())
	}
	<-done
	if maxCalls != 3 {
		if hits.Load() != 1 || app.value != "broken" || server.Submitted() {
			t.Fatal("upstream loop retried refused model or mutated", hits.Load(), app.value)
		}
		return
	}
	if hits.Load() != 3 || app.value != "fixed" || !server.Submitted() || budget.Remaining().MaxCalls != 0 {
		t.Fatal("provider/budget mismatch", hits.Load(), budget.Remaining())
	}
}
