package llmbroker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
)

// openTestLedger builds a small aggregate budget for wiring tests.
func openTestLedger(maxUSD float64, maxCalls int) *experiment.Ledger {
	l, err := experiment.OpenLedger(experiment.Budget{
		MaxUSD: maxUSD, MaxCalls: maxCalls, MaxTokens: 1 << 20, MaxSteps: 1 << 10, MaxSeconds: 3600,
	}, time.Now())
	if err != nil {
		panic(err)
	}
	return l
}

// The ledger's aggregate cap refuses a call BEFORE any provider effect when
// the worst case no longer fits, even though the per-run cap would allow it.
func TestExperimentLedgerBlocksCallBeforeProviderEffect(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	var hits int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.0004,"prompt_tokens":10,"completion_tokens":5}}`))
	}))
	defer ts.Close()
	c := cfg(ts.URL)
	c.MaxTokens = 100
	b, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	// Worst case per call: (len(body)+256)*InPerM/1e6 + 100*OutPerM/1e6.
	// With InPerM=OutPerM=1 and a small body the worst case is ~0.0005.
	// The shared one-call allowance fits one effect; another broker cannot reset it.
	l := openTestLedger(0.001, 1)
	b.SetExperimentLedger(l, "attempt-01")
	if _, err := b.Complete(context.Background(), "hi"); err != nil {
		t.Fatalf("first call should pass: %v", err)
	}
	if _, err := b.Complete(context.Background(), "hi"); err == nil ||
		!strings.Contains(err.Error(), "budget") {
		t.Fatalf("second call must fail closed on the aggregate budget, got %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("provider saw %d requests; the refused call must never leave the host", got)
	}
}

// An unknown billing outcome (HTTP failure does not establish zero billed
// usage) settles unknown: worst case stands and the experiment STOPS.
func TestExperimentLedgerUnknownOutcomeStopsExperiment(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	var hits int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer ts.Close()
	b, err := New(cfg(ts.URL))
	if err != nil {
		t.Fatal(err)
	}
	l := openTestLedger(1, 10)
	b.SetExperimentLedger(l, "attempt-01")
	if _, err := b.Complete(context.Background(), "hi"); err == nil {
		t.Fatal("call should fail")
	}
	closed, reason := l.Closed()
	if !closed || !strings.Contains(reason, "unknown") {
		t.Fatalf("ledger must stop on unknown billing outcome: %v %q", closed, reason)
	}
	// A fresh broker on the same closed ledger refuses before any effect.
	b2, _ := New(cfg(ts.URL))
	b2.SetExperimentLedger(l, "attempt-02")
	if _, err := b2.Complete(context.Background(), "hi"); err == nil ||
		!strings.Contains(err.Error(), "closed") {
		t.Fatalf("closed ledger must refuse new effects, got %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("provider saw %d requests after the experiment stopped", got)
	}
}

// Confirmed usage below the reserve releases the difference.
func TestExperimentLedgerSettleReleasesUnusedReserve(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.0001,"prompt_tokens":10,"completion_tokens":5}}`))
	}))
	defer ts.Close()
	b, err := New(cfg(ts.URL))
	if err != nil {
		t.Fatal(err)
	}
	l := openTestLedger(1, 10)
	b.SetExperimentLedger(l, "attempt-01")
	before := l.Remaining()
	if _, err := b.Complete(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	after := l.Remaining()
	// The aggregate must be charged exactly the confirmed cost, not the
	// (larger) worst-case reserve: the release put the difference back.
	_ = before
	spent := 1 - after.MaxUSD
	if spent < 0.00009 || spent > 0.00011 {
		t.Fatalf("aggregate should be charged the confirmed 0.0001, charged %v", spent)
	}
}

// Without a ledger the broker keeps its per-run-only behavior.
func TestNoLedgerKeepsPerRunOnlyAccounting(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.001}}`))
	}))
	defer ts.Close()
	b, err := New(cfg(ts.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Complete(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	if b.Spent() != 0.001 {
		t.Fatalf("spent %v", b.Spent())
	}
}

// Negative token counts make the billing outcome unreadable: the experiment
// stops and the reservation's worst case stands.
func TestExperimentLedgerNegativeTokenUsageStopsExperiment(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.001,"prompt_tokens":-5,"completion_tokens":3}}`))
	}))
	defer ts.Close()
	b, err := New(cfg(ts.URL))
	if err != nil {
		t.Fatal(err)
	}
	l := openTestLedger(1, 10)
	b.SetExperimentLedger(l, "attempt-01")
	if _, err := b.Complete(context.Background(), "hi"); err == nil {
		t.Fatal("call with negative token usage must fail")
	}
	closed, reason := l.Closed()
	if !closed || !strings.Contains(reason, "unknown") {
		t.Fatalf("ledger must stop on unusable token usage: %v %q", closed, reason)
	}
}
