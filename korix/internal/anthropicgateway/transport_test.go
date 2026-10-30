package anthropicgateway

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"time"

	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeDoer struct {
	t        *testing.T
	requests int
	badID    bool
}

func (f *fakeDoer) RoundTrip(r *http.Request) (*http.Response, error) {
	f.requests++
	if r.Header.Get("Authorization") != "Bearer local-fake-key" {
		f.t.Error("wrong credential scope")
	}
	h := http.Header{}
	body := ""
	if r.Method == "POST" {
		raw, _ := io.ReadAll(r.Body)
		if string(raw) != `{"exact":"private raw"}` || r.URL.String() != "https://openrouter.ai/api/v1/messages?beta=true" || r.Header.Get("Anthropic-Beta") != "exact-beta" {
			f.t.Error("raw native transport changed")
		}
		h.Set("Content-Type", "text/event-stream")
		h.Set("X-Generation-Id", "gen-native")
		if f.badID {
			h.Set("Content-Type", "text/event-stream")
			h.Set("X-Generation-Id", "msg-wrong")
		}
		body = `event: message_start
data: {"type":"message_start","message":{"type":"message","role":"assistant","model":"anthropic/claude-sonnet-4"}}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}

event: message_stop
data: {"type":"message_stop"}

`
	} else {
		if r.URL.String() != "https://openrouter.ai/api/v1/generation?id=gen-native" {
			f.t.Error("lookup identity changed")
		}
		body = `{"data":{"id":"gen-native","model":"anthropic/claude-sonnet-4","provider_name":"Anthropic","cancelled":false,"is_byok":false,"streamed":true,"finish_reason":"stop","total_cost":0.001,"native_tokens_prompt":100,"native_tokens_completion":20}}`
	}
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}
func TestNativeInjectedTransportKeepsExactContextHeaderAndReceiptIdentity(t *testing.T) {
	d := &fakeDoer{t: t}
	transport, e := NewTransport(d, "https://openrouter.ai/api/v1", "local-fake-key", "anthropic/claude-sonnet-4", "Anthropic")
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.WithValue(context.Background(), transportKey{}, TransportMetadata{"beta=true", "exact-beta", "2023-06-01"})
	response, e := transport.Forward(ctx, []byte(`{"exact":"private raw"}`))
	if e != nil || response.GenerationID != "gen-native" {
		t.Fatal(response, e)
	}
	receipt, e := transport.Reconcile(context.WithValue(ctx, reservationKey{}, 1000), response.GenerationID)
	if e != nil || receipt.USD != .001 || receipt.Tokens != 1000 || d.requests != 2 {
		t.Fatal(receipt, e)
	}
	d.badID = true
	if _, e := transport.Forward(ctx, []byte(`{"exact":"private raw"}`)); e == nil {
		t.Fatal("msg identity accepted")
	}
}

func TestNativeStreamRefusesTruncationErrorAndEarlyStop(t *testing.T) {
	model := "anthropic/claude-sonnet-4"
	for _, raw := range []string{"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n", "event: error\ndata: {\"type\":\"error\"}\n\n", "event: message_start\ndata: {}"} {
		if validateNativeStream([]byte(raw), model) == nil {
			t.Fatal("incomplete stream accepted")
		}
	}
}

func TestInjectedNativeTransportRefusesUnboundReceipt(t *testing.T) {
	d := &fakeDoer{t: t}
	transport, e := NewTransport(d, "https://openrouter.ai/api/v1", "local-fake-key", "anthropic/claude-sonnet-4", "Anthropic")
	if e != nil {
		t.Fatal(e)
	}
	if _, e := transport.Reconcile(context.Background(), "gen-native"); e == nil || d.requests != 0 {
		t.Fatal("unbound receipt accepted")
	}
}

type functionRoundTrip func(*http.Request) (*http.Response, error)

func (f functionRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestFullBoundaryInjectedTransportRetainsExactReservationAndStopsMissingReceipt(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprint(missing), func(t *testing.T) {
			calls := 0
			lookups := 0
			model := "anthropic/claude-sonnet-4"
			ledger, e := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 2000, MaxSteps: 10, MaxSeconds: 60}, time.Now())
			if e != nil {
				t.Fatal(e)
			}
			trip := functionRoundTrip(func(r *http.Request) (*http.Response, error) {
				h := http.Header{}
				body := ""
				status := 200
				if r.Method == "POST" {
					calls++
					if ledger.Remaining().MaxCalls != 1 || ledger.Remaining().MaxTokens != 1000 {
						t.Fatal("not reserved first")
					}
					h.Set("Content-Type", "text/event-stream")
					h.Set("X-Generation-Id", "gen-integrated")
					body = `event: message_start
data: {"type":"message_start","message":{"type":"message","role":"assistant","model":"anthropic/claude-sonnet-4"}}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}

event: message_stop
data: {"type":"message_stop"}

`
				} else {
					lookups++
					body = `{"data":{"id":"gen-integrated","model":"anthropic/claude-sonnet-4","provider_name":"Anthropic","cancelled":false,"is_byok":false,"streamed":true,"finish_reason":"stop","total_cost":0.001,"native_tokens_prompt":100,"native_tokens_completion":20}}`
					if missing {
						status = 404
						body = "not ready"
					}
				}
				return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})
			transport, e := NewTransport(trip, "https://openrouter.ai/api/v1", "local-fake-key", model, "Anthropic")
			if e != nil {
				t.Fatal(e)
			}
			boundary, e := New(ledger, "transport-integration", model, "Anthropic", transport.Forward, transport.Reconcile)
			if e != nil {
				t.Fatal(e)
			}
			ctx := context.WithValue(context.Background(), transportKey{}, TransportMetadata{})
			out, e := boundary.Complete(ctx, Request{[]byte(`{"model":"anthropic/claude-sonnet-4"}`), .01, 1000})
			if calls != 1 || lookups != 1 {
				t.Fatal("incorrect provider/receipt calls")
			}
			if missing {
				if e == nil || len(out) != 0 {
					t.Fatal("unknown output released")
				}
				if _, e := ledger.Reserve("later", .001, 1); e == nil {
					t.Fatal("unknown did not stop")
				}
			} else {
				if e != nil || len(out) == 0 || ledger.Remaining().MaxTokens != 1000 {
					t.Fatal("full token reservation not retained", e, ledger.Remaining())
				}
			}
		})
	}
}
