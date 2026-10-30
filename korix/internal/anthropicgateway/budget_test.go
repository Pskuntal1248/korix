package anthropicgateway

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"strings"
	"testing"
	"time"
)

func TestReserveBeforeRawForwardAndConfirmBeforeRelease(t *testing.T) {
	l, e := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 1000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	confirmed := 0
	body := []byte(`{"model":"anthropic/claude-sonnet-4","messages":[{"role":"user","content":"exact original context"}]}`)
	b, e := New(l, "attempt-a", "anthropic/claude-sonnet-4", "Anthropic", func(c context.Context, raw []byte) (Response, error) {
		calls++
		if l.Remaining().MaxCalls != 1 || string(raw) != string(body) {
			t.Fatal("not reserved or raw body changed")
		}
		return Response{[]byte("exact SSE bytes"), "gen-one"}, nil
	}, func(c context.Context, id string) (Receipt, error) {
		confirmed++
		return Receipt{id, .001, 15, "anthropic/claude-sonnet-4", "Anthropic"}, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	out, e := b.Complete(context.Background(), Request{body, .01, 500})
	if e != nil || string(out) != "exact SSE bytes" || calls != 1 || confirmed != 1 {
		t.Fatal(string(out), e, calls, confirmed)
	}
}
func TestUnknownReceiptStopsSharedLedgerAndNeverReleases(t *testing.T) {
	for _, mode := range []string{"transport", "id", "receipt", "mismatch", "wrong-model", "provider", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 3, MaxTokens: 1000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
			calls := 0
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b, _ := New(l, "attempt-a", "anthropic/claude-sonnet-4", "Anthropic", func(context.Context, []byte) (Response, error) {
				calls++
				if mode == "transport" {
					return Response{}, errors.New("unconfirmed")
				}
				id := "gen-one"
				if mode == "id" {
					id = "msg-other"
				}
				return Response{[]byte("must not release"), id}, nil
			}, func(context.Context, string) (Receipt, error) {
				if mode == "receipt" {
					return Receipt{}, errors.New("missing")
				}
				r := Receipt{"gen-one", .001, 15, "anthropic/claude-sonnet-4", "Anthropic"}
				switch mode {
				case "mismatch":
					r.GenerationID = "gen-two"
				case "wrong-model":
					r.Model = "other"
				case "provider":
					r.Provider = "fallback"
				case "cancel":
					cancel()
				}
				return r, nil
			})
			out, e := b.Complete(ctx, Request{[]byte(`{"model":"anthropic/claude-sonnet-4"}`), .01, 500})
			if e == nil || len(out) != 0 {
				t.Fatal("unknown was released")
			}
			_, e = b.Complete(context.Background(), Request{[]byte(`{"model":"anthropic/claude-sonnet-4"}`), .01, 500})
			if e == nil || calls != 1 {
				t.Fatal("unknown retried", calls, e)
			}
			if _, e = l.Reserve("another-attempt", .001, 1); e == nil {
				t.Fatal("aggregate budget survived unknown outcome")
			}
		})
	}
}
func TestInsufficientBudgetRefusesBeforeForward(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .001, MaxCalls: 1, MaxTokens: 1000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	b, _ := New(l, "attempt-a", "anthropic/claude-sonnet-4", "Anthropic", func(context.Context, []byte) (Response, error) {
		t.Fatal("paid effect before admission")
		return Response{}, nil
	}, func(context.Context, string) (Receipt, error) { t.Fatal("unexpected receipt"); return Receipt{}, nil })
	_, e := b.Complete(context.Background(), Request{[]byte(`{"model":"anthropic/claude-sonnet-4"}`), .01, 500})
	if e == nil {
		t.Fatal("overspend admitted")
	}
}
func TestNoArbitraryModelOrProvider(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 1000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	for _, model := range []string{"openai/gpt-4o-mini", strings.Repeat("a", 200)} {
		if _, e := New(l, "attempt-a", model, "Anthropic", nil, nil); e == nil {
			t.Fatal("arbitrary model admitted")
		}
	}
}

func TestRawModelMismatchRejectedBeforeEffects(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 2, MaxTokens: 1000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	b, _ := New(l, "attempt-a", "anthropic/claude-sonnet-4", "Anthropic", func(context.Context, []byte) (Response, error) {
		t.Fatal("unvalidated request forwarded")
		return Response{}, nil
	}, func(context.Context, string) (Receipt, error) { return Receipt{}, nil })
	for _, body := range []string{`{"model":"other"}`, `{"model":"anthropic/claude-sonnet-4","model":"other"}`, `{"model":"anthropic/claude-sonnet-4"} {}`, `null`} {
		if _, e := b.Complete(context.Background(), Request{[]byte(body), .01, 500}); e == nil {
			t.Fatal("invalid model admitted", body)
		}
	}
	if l.Remaining().MaxCalls != 2 {
		t.Fatal("free invalid validation spent allowance")
	}
}

func TestGenerationReceiptCannotBeReusedAcrossCalls(t *testing.T) {
	l, _ := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 3, MaxTokens: 2000, MaxSteps: 100, MaxSeconds: 60}, time.Now())
	receipts := 0
	b, _ := New(l, "attempt-a", "anthropic/claude-sonnet-4", "Anthropic", func(context.Context, []byte) (Response, error) { return Response{[]byte("body"), "gen-same"}, nil }, func(context.Context, string) (Receipt, error) {
		receipts++
		return Receipt{"gen-same", .001, 15, "anthropic/claude-sonnet-4", "Anthropic"}, nil
	})
	r := Request{[]byte(`{"model":"anthropic/claude-sonnet-4"}`), .01, 500}
	if _, e := b.Complete(context.Background(), r); e != nil {
		t.Fatal(e)
	}
	if out, e := b.Complete(context.Background(), r); e == nil || len(out) != 0 || receipts != 1 {
		t.Fatal("duplicate receipt reused", string(out), e, receipts)
	}
	if _, e := l.Reserve("next", .001, 1); e == nil {
		t.Fatal("duplicate receipt did not STOP experiment")
	}
}
