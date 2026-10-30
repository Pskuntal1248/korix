package llmbroker

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/anthropicgateway"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type nativeTrip func(*http.Request) (*http.Response, error)

func (f nativeTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestConfiguredAnthropicEnvelopeUsesSameLedgerPreservesNativeAndNoTextFallback(t *testing.T) {
	model := "anthropic/claude-sonnet-4"
	calls := 0
	t.Setenv("KORIX_NATIVE_FAKE", "local-fake")
	p := &anthropicgateway.PricePolicy{Model: model, ContextTokens: 1000, MaxOutputTokens: 100, InputUSDPerMillion: 1, CacheWriteUSDPerMillion: 2, OutputUSDPerMillion: 1}
	hp := &anthropicgateway.HTTPPolicy{Version: "2023-06-01"}
	b, e := New(Config{Endpoint: "https://openrouter.ai/api/v1/chat/completions", Model: model, KeyEnv: "KORIX_NATIVE_FAKE", ExtendedNative: true, NativeMessagesPolicy: p, NativeMessagesHTTPPolicy: hp, InPerM: 1, OutPerM: 1, MaxRunUSD: .05})
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 5000, MaxSteps: 10, MaxSeconds: 60}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	b.SetExperimentLedger(ledger, "native-envelope")
	b.nativeTransport = nativeTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		h := http.Header{}
		body := ""
		if r.Method == "POST" {
			h.Set("X-Generation-Id", "gen-wired")
			h.Set("Content-Type", "text/event-stream")
			raw, _ := io.ReadAll(r.Body)
			var request map[string]any
			_ = json.Unmarshal(raw, &request)
			route, ok := request["provider"].(map[string]any)
			if !ok || route["allow_fallbacks"] != false || route["require_parameters"] != true || route["data_collection"] != "deny" {
				t.Error("missing controller route protections")
			}
			if !strings.Contains(string(raw), `"private exact"`) {
				t.Error("body changed")
			}
			body = `event: message_start
data: {"type":"message_start","message":{"type":"message","role":"assistant","model":"anthropic/claude-sonnet-4"}}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}

event: message_stop
data: {"type":"message_stop"}

`
		} else {
			body = `{"data":{"id":"gen-wired","model":"anthropic/claude-sonnet-4","provider_name":"Anthropic","is_byok":false,"cancelled":false,"streamed":true,"finish_reason":"stop","total_cost":0.0001,"native_tokens_prompt":20,"native_tokens_completion":5}}`
		}
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	raw, _ := json.Marshal(map[string]string{"body": `{"model":"anthropic/claude-sonnet-4","stream":true,"max_tokens":100,"messages":[{"role":"user","content":"private exact"}]}`, "version": "2023-06-01"})
	if _, e := b.CompleteAnthropic(context.Background(), string(raw)); e != nil {
		t.Fatal(e)
	}
	if calls != 2 || ledger.Remaining().MaxCalls != 1 || ledger.Remaining().MaxTokens != 3900 {
		t.Fatal("unshared ledger", calls, ledger.Remaining())
	}
	if _, e := b.CompleteAnthropic(context.Background(), strings.Replace(string(raw), "2023-06-01", "wrong", 1)); e == nil || calls != 2 {
		t.Fatal("metadata bypass")
	}
}
