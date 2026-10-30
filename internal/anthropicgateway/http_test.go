package anthropicgateway

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPRawSSEWithheldUntilSettlement(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 10000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	calls, receipts := 0, 0
	raw := `{"model":"anthropic/claude-sonnet-4","stream":true,"messages":[{"role":"user","content":"complete original context"}]}`
	wire := []byte("event: message_start\ndata: {\"unmodified\":true}\n\nevent: message_stop\ndata: {}\n\n")
	b, e := New(l, "http-test", "anthropic/claude-sonnet-4", "Anthropic", func(_ context.Context, body []byte) (Response, error) {
		calls++
		if string(body) != raw {
			t.Error("rewritten request")
		}
		return Response{Body: wire, GenerationID: "gen-http"}, nil
	}, func(context.Context, string) (Receipt, error) {
		receipts++
		return Receipt{GenerationID: "gen-http", Model: "anthropic/claude-sonnet-4", Provider: "Anthropic", USD: .0001, Tokens: 10}, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	bearer := strings.Repeat("x", 32)
	h, e := NewHTTP(b, bearer, func(body []byte) (Request, error) { return Request{Body: body, WorstUSD: .001, WorstTokens: 1000}, nil })
	if e != nil {
		t.Fatal(e)
	}
	run := func(path, auth, beta string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", auth)
		r.Header.Set("Anthropic-Beta", beta)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, w := range []*httptest.ResponseRecorder{run("/v1/messages", "", ""), run("/v1/messages?redirect=evil", "Bearer "+bearer, ""), run("/v1/messages", "Bearer "+bearer, "unreviewed-beta"), run("/v1/messages/count_tokens", "Bearer "+bearer, "")} {
		if w.Code == 200 {
			t.Fatal("unsupported request passed")
		}
	}
	if calls != 0 {
		t.Fatal("invalid request forwarded")
	}
	w := run("/v1/messages", "Bearer "+bearer, "")
	if w.Code != 200 || w.Body.String() != string(wire) || w.Header().Get("Content-Type") != "text/event-stream" || receipts != 1 || calls != 1 {
		t.Fatal(w.Code, w.Body.String(), calls, receipts)
	}
}
func TestHTTPUnknownBillingNeverReleasesToolEvent(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 10000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	b, _ := New(l, "http-test", "anthropic/claude-sonnet-4", "Anthropic", func(context.Context, []byte) (Response, error) {
		return Response{Body: []byte("event: tool_use\ndata: SECRET_UNSETTLED_ACTION\n\n"), GenerationID: "gen-unknown"}, nil
	}, func(context.Context, string) (Receipt, error) { return Receipt{}, errors.New("receipt missing") })
	h, _ := NewHTTP(b, strings.Repeat("x", 32), func(body []byte) (Request, error) { return Request{body, .001, 1000}, nil })
	r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"anthropic/claude-sonnet-4"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+strings.Repeat("x", 32))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code == 200 || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal("unsettled action released")
	}
}

func TestNativeMetadataPolicyNeverSilentlyDropsBetaQuery(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 10000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	forwards := 0
	b, _ := New(l, "native-http", "anthropic/claude-sonnet-4", "Anthropic", func(ctx context.Context, raw []byte) (Response, error) {
		forwards++
		m, ok := NativeTransportMetadata(ctx)
		if !ok || m.RawQuery != "beta=true" || m.Beta != "exact-beta" || m.Version != "2023-06-01" {
			t.Error("metadata changed", m)
		}
		return Response{Body: []byte(`{"exact":"native"}`), GenerationID: "gen-meta"}, nil
	}, func(context.Context, string) (Receipt, error) {
		return Receipt{GenerationID: "gen-meta", Model: "anthropic/claude-sonnet-4", Provider: "Anthropic", USD: .0001, Tokens: 10}, nil
	})
	bearer := strings.Repeat("x", 32)
	h, e := NewHTTPWithPolicy(b, bearer, func(raw []byte) (Request, error) { return Request{raw, .001, 1000}, nil }, HTTPPolicy{RawQuery: "beta=true", Beta: "exact-beta", Version: "2023-06-01"})
	if e != nil {
		t.Fatal(e)
	}
	for i, beta := range []string{"drifted-beta", "exact-beta"} {
		r := httptest.NewRequest("POST", "/v1/messages?beta=true", strings.NewReader(`{"model":"anthropic/claude-sonnet-4"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+bearer)
		r.Header.Set("Anthropic-Version", "2023-06-01")
		r.Header.Set("Anthropic-Beta", beta)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (w.Code == 200) != (i == 1) {
			t.Fatal("wrong native metadata acceptance", w.Code)
		}
	}
	if forwards != 1 {
		t.Fatal("invalid beta consumed effect", forwards)
	}
}

func TestAmbiguousHTTPHeadersRefuseBeforeAdmission(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 10000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	b, _ := New(l, "http-test", "anthropic/claude-sonnet-4", "Anthropic", func(context.Context, []byte) (Response, error) { t.Fatal("unexpected forward"); return Response{}, nil }, func(context.Context, string) (Receipt, error) { return Receipt{}, nil })
	h, _ := NewHTTP(b, strings.Repeat("x", 32), func(raw []byte) (Request, error) {
		t.Fatal("ambiguous framing reached admission")
		return Request{}, nil
	})
	for _, kind := range []string{"auth", "content", "beta", "version", "mimetype"} {
		r := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"anthropic/claude-sonnet-4"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+strings.Repeat("x", 32))
		switch kind {
		case "auth":
			r.Header.Add("Authorization", "Bearer other")
		case "content":
			r.Header.Add("Content-Type", "application/json")
		case "beta":
			r.Header.Add("Anthropic-Beta", "one")
			r.Header.Add("Anthropic-Beta", "two")
		case "version":
			r.Header.Add("Anthropic-Version", "2023-06-01")
			r.Header.Add("Anthropic-Version", "other")
		case "mimetype":
			r.Header.Set("Content-Type", "application/json-but-not-json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == 200 {
			t.Fatal("ambiguous accepted", kind)
		}
	}
}
