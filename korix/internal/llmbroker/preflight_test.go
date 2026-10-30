package llmbroker

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFixedSourcePreflightSharesLedgerNoArbitrarySchemas(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body chatReq
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Fatal("body")
		}
		message := `{"role":"assistant","content":"ok"}`
		finish := "stop"
		if calls == 2 {
			if len(body.Tools) != 1 || body.Tools[0].Function.Name != "preflight_echo" {
				t.Error("not fixed echo")
			}
			message = `{"role":"assistant","content":"","tool_calls":[{"id":"echo-one","type":"function","function":{"name":"preflight_echo","arguments":"{\"value\":\"ok\"}"}}]}`
			finish = "tool_calls"
		} else if len(body.Tools) != 0 {
			t.Error("text probe tools")
		}
		fmt.Fprintf(w, `{"choices":[{"message":%s,"finish_reason":%q}],"usage":{"cost":0.000001,"prompt_tokens":20,"completion_tokens":5}}`, message, finish)
	}))
	defer server.Close()
	t.Setenv("KORIX_PREFLIGHT_FAKE", "local-fake")
	b, e := New(Config{Endpoint: server.URL, Model: "fake-model", KeyEnv: "KORIX_PREFLIGHT_FAKE", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 100})
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 10000, MaxSteps: 10, MaxSeconds: 60}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	b.SetExperimentLedger(ledger, "source-preflight")
	for _, mode := range []string{"text", "tool"} {
		if _, e := b.CompletePreflight(context.Background(), mode); e != nil {
			t.Fatal(e)
		}
	}
	if ledger.Remaining().MaxCalls != 0 || calls != 2 {
		t.Fatal("unaccounted probe")
	}
	if _, e := b.CompletePreflight(context.Background(), "arbitrary"); e == nil || calls != 2 {
		t.Fatal("arbitrary schema accepted")
	}
}
