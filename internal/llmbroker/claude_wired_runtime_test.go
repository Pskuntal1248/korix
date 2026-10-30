package llmbroker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/anthropicgateway"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"io"

	"net/http"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type wiredRepairApp struct{ value string }

func (a *wiredRepairApp) Env(context.Context) (map[string]string, error) {
	return map[string]string{"APP_MODE": a.value}, nil
}
func (a *wiredRepairApp) SetEnv(_ context.Context, key, value string) (string, error) {
	if key != "APP_MODE" {
		return "", errors.New("key refused")
	}
	a.value = value
	return "simulated recreation, not Docker", nil
}

// Optional real official executable, isolated kernel network, scripted inference.
// No provider key or network dial to an outside service is used or enabled.
func TestOfficialClaudeRuntimeThroughConfiguredBroker(t *testing.T) {
	if os.Getenv("KORIX_CLAUDE_ISOLATED_TEST") != "1" {
		binary := os.Getenv("KORIX_CLAUDE_OFFICIAL_BINARY")
		if binary == "" {
			t.Skip("optional pinned official Claude binary required")
		}
		raw, e := os.ReadFile(binary)
		if e != nil {
			t.Fatal(e)
		}
		hash := sha256.Sum256(raw)
		if hex.EncodeToString(hash[:]) != "4487042b4c4f5d88d4568f68ae98aae0b1ffae58864cf57fb868641bc5f84594" {
			t.Fatal("wrong official executable")
		}
		self, _ := os.Executable()
		modules, e := filepath.Abs("../../agents")
		if e != nil {
			t.Fatal(e)
		}
		args := []string{"--unshare-all", "--die-with-parent", "--new-session", "--ro-bind", "/usr", "/usr", "--ro-bind", "/bin", "/bin", "--ro-bind", "/lib", "/lib", "--ro-bind", "/lib64", "/lib64", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--dir", "/app", "--ro-bind", self, "/app/test", "--ro-bind", binary, "/app/claude", "--ro-bind", modules, "/app/modules", "--clearenv", "--setenv", "PATH", "/usr/bin:/bin", "--setenv", "KORIX_CLAUDE_ISOLATED_TEST", "1", "/app/test", "-test.run=^TestOfficialClaudeRuntimeThroughConfiguredBroker$", "-test.v"}
		for _, mode := range []string{"pass", "repair-sim", "receipt-unknown", "insufficient"} {
			isolated := append([]string(nil), args...)
			at := len(isolated) - 3
			isolated = append(isolated[:at], append([]string{"--setenv", "KORIX_CLAUDE_CASE", mode}, isolated[at:]...)...)
			cmd := exec.Command("bwrap", isolated...)
			out, e := cmd.CombinedOutput()
			if e != nil {
				t.Fatalf("isolated %s failed: %v %s", mode, e, out)
			}
			t.Log(mode, string(out))
		}
		return
	}
	mode := os.Getenv("KORIX_CLAUDE_CASE")
	usd := .05
	if mode == "insufficient" {
		usd = .00001
	}
	budget, e := experiment.OpenLedger(experiment.Budget{MaxUSD: usd, MaxCalls: 3, MaxTokens: 700000, MaxSteps: 100, MaxSeconds: 30}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	tools := []string{"submit"}
	if mode == "repair-sim" {
		tools = append(tools, "set_env")
	}
	policy, e := gateway.NewPolicy(tools, nil, gateway.Limits{MaxCalls: 10})
	if e != nil {
		t.Fatal(e)
	}
	app := &wiredRepairApp{value: "broken"}
	controller := &gateway.Server{Policy: policy, Ledger: budget, Exec: app, VisibleEnv: map[string]bool{"APP_MODE": true}}
	calls, receipts := 0, 0
	model := "anthropic/claude-sonnet-4"
	beta := "claude-code-20250219,interleaved-thinking-2025-05-14,context-management-2025-06-27,thinking-token-count-2026-05-13,thinking-display-updates-2026-08-18"
	scriptForward := func(ctx context.Context, body []byte) (anthropicgateway.Response, error) {
		calls++
		meta, ok := anthropicgateway.NativeTransportMetadata(ctx)
		if !ok || meta.RawQuery != "beta=true" || meta.Beta != beta || meta.Version != "2023-06-01" {
			t.Error("native metadata lost", meta)
		}
		if budget.Remaining().MaxCalls != 3-calls {
			t.Error("request not reserved first")
		}
		var request map[string]any
		if json.Unmarshal(body, &request) != nil || request["model"] != model {
			t.Error("raw model mismatch")
		}
		tool := calls == 1 || (mode == "repair-sim" && calls == 2)
		block := map[string]any{"type": "text", "text": ""}
		delta := map[string]any{"type": "text_delta", "text": "LOCAL SCRIPTED RESPONSE ONLY"}
		stop := "end_turn"
		if tool {
			block = map[string]any{"type": "tool_use", "id": "local-submit", "name": "mcp__korix__submit", "input": map[string]any{}}
			argument := "{}"
			if mode == "repair-sim" && calls == 1 {
				block["name"] = "mcp__korix__set_env"
				argument = `{"key":"APP_MODE","value":"ok"}`
			}
			block["id"] = fmt.Sprint("tool-local-", calls)
			delta = map[string]any{"type": "input_json_delta", "partial_json": argument}
			stop = "tool_use"
		}
		events := []map[string]any{{"type": "message_start", "message": map[string]any{"id": fmt.Sprint("msg_local_", calls), "type": "message", "role": "assistant", "model": model, "content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 100, "output_tokens": 0}}}, {"type": "content_block_start", "index": 0, "content_block": block}, {"type": "content_block_delta", "index": 0, "delta": delta}, {"type": "content_block_stop", "index": 0}, {"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 6}}, {"type": "message_stop"}}
		var wire strings.Builder
		for _, event := range events {
			data, _ := json.Marshal(event)
			fmt.Fprintf(&wire, "event: %s\ndata: %s\n\n", event["type"], data)
		}
		return anthropicgateway.Response{Body: []byte(wire.String()), GenerationID: fmt.Sprint("gen-local-", calls)}, nil
	}
	scriptReceipt := func(_ context.Context, id string) (anthropicgateway.Receipt, error) {
		receipts++
		if mode == "receipt-unknown" {
			return anthropicgateway.Receipt{}, errors.New("synthetic unknown receipt")
		}
		return anthropicgateway.Receipt{GenerationID: id, USD: .0001, Tokens: 106, Model: model, Provider: "Anthropic"}, nil
	}
	reservedTokens := 0
	// Test-only fixed-host RoundTripper. It never opens a socket or forwards the
	// local placeholder bearer; it exercises production-shaped native transport.
	nativeTripHook := nativeTrip(func(r *http.Request) (*http.Response, error) {
		header := http.Header{}
		var raw []byte
		status := 200
		if r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			var nativeRequest map[string]any
			_ = json.Unmarshal(body, &nativeRequest)
			reservedTokens += 200000 + int(nativeRequest["max_tokens"].(float64))
			response, e := scriptForward(r.Context(), body)
			if e != nil {
				return nil, e
			}
			header.Set("Content-Type", "text/event-stream")
			header.Set("X-Generation-Id", response.GenerationID)
			raw = response.Body
		} else {
			receipt, e := scriptReceipt(r.Context(), r.URL.Query().Get("id"))
			if e != nil {
				status = 404
				raw = []byte(`{"error":"local missing receipt"}`)
			} else {
				raw, _ = json.Marshal(map[string]any{"data": map[string]any{"id": receipt.GenerationID, "model": model, "provider_name": "Anthropic", "is_byok": false, "cancelled": false, "streamed": true, "finish_reason": "stop", "total_cost": receipt.USD, "native_tokens_prompt": 100, "native_tokens_completion": 6}})
			}
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil

	})
	t.Setenv("KORIX_TEST_NATIVE_KEY", "local-placeholder-key")
	broker, e := New(Config{Endpoint: "https://openrouter.ai/api/v1/chat/completions", Model: model, KeyEnv: "KORIX_TEST_NATIVE_KEY", ExtendedNative: true, InPerM: .001, OutPerM: .001, MaxRunUSD: usd, NativeMessagesPolicy: &anthropicgateway.PricePolicy{Model: model, ContextTokens: 200000, MaxOutputTokens: 64000, InputUSDPerMillion: .001, CacheWriteUSDPerMillion: .002, OutputUSDPerMillion: .001}, NativeMessagesHTTPPolicy: &anthropicgateway.HTTPPolicy{RawQuery: "beta=true", Beta: beta, Version: "2023-06-01"}})
	if e != nil {
		t.Fatal(e)
	}
	broker.SetExperimentLedger(budget, "wired-native")
	broker.nativeTransport = nativeTripHook
	controller.Broker = broker
	policy, e = gateway.NewPolicy(append(tools, "llm"), nil, gateway.Limits{MaxCalls: 20, MaxPrompt: 128 << 10, ModelTimeout: 25 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	controller.Policy = policy
	ctx, cancel := context.WithTimeout(context.Background(), 27*time.Second)
	defer cancel()

	catalog, e := MCPTools(tools)
	if e != nil {
		t.Fatal(e)
	}
	catalogBytes, _ := json.Marshal(catalog)
	if e = os.WriteFile("/tmp/tools.json", catalogBytes, 0600); e != nil {
		t.Fatal(e)
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-m", "korix_adapter.supervisor", "--timeout", "25", "--claude-catalog", "/tmp/tools.json", "--controller-generation", "--opencode-max-tokens", "64000", "--anthropic-native", "--", "/usr/bin/python3", "-m", "korix_adapter.claude_launch", "--binary", "/app/claude", "--sha256", "4487042b4c4f5d88d4568f68ae98aae0b1ffae58864cf57fb868641bc5f84594", "--catalog", "/tmp/tools.json", "--max-turns", "4")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "PYTHONPATH=/app/modules", "TMPDIR=/tmp", "KORIX_NATIVE_ENVELOPE=full-client", "KORIX_MODEL_MAX_TOKENS=64000", "KORIX_AGENT_SECONDS=25", "KORIX_ANTHROPIC_MODEL=" + model, "KORIX_ANTHROPIC_BETA=" + beta, "KORIX_ANTHROPIC_QUERY=beta=true", "KORIX_ANTHROPIC_VERSION=2023-06-01", "KORIX_TASK=Use the declared tool to complete the local scripted task."}
	input, e := cmd.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	output, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	streamErr := controller.ServeStream(ctx, output, input)
	input.Close()
	waitErr := cmd.Wait()
	out := stderr.String()
	if mode == "pass" || mode == "repair-sim" {
		if streamErr != nil || waitErr != nil {
			t.Fatalf("wired runtime failed: stream%v process%v %s", streamErr, waitErr, out)
		}
	}
	if mode != "pass" && mode != "repair-sim" {
		if controller.Submitted() {
			t.Fatal("unsettled output reached controller")
		}
		if mode == "insufficient" && (calls != 0 || receipts != 0) {
			t.Fatal("inference before affordability", calls, receipts)
		}
		if mode == "receipt-unknown" {
			if calls != 1 || receipts != 1 {
				t.Fatal("ambiguous billing retried", calls, receipts)
			}
			if _, e := budget.Reserve("new-attempt", .0001, 1); e == nil {
				t.Fatal("unknown did not close aggregate")
			}
		}
		t.Log(mode, string(out))
		return
	}
	expectedCalls, expectedSteps := 2, 97
	if mode == "repair-sim" {
		expectedCalls = 3
		expectedSteps = 95
		if app.value != "ok" {
			t.Fatal("independent simulated health check failed")
		}
	}
	if !controller.Submitted() || budget.Remaining().MaxSteps != expectedSteps {
		t.Fatal("actual MCP did not reach shared gateway ledger", controller.Submitted(), budget.Remaining())
	}
	if calls != expectedCalls || receipts != expectedCalls || budget.Remaining().MaxCalls != 3-expectedCalls || budget.Remaining().MaxTokens != 700000-reservedTokens {
		t.Fatal("shared model accounting mismatch", calls, receipts, budget.Remaining())
	}
	t.Log(string(out))
}
