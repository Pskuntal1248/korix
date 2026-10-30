package llmbroker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKeyLimitReadOnlyFailClosed(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		status     int
		ok         bool
	}{
		{"bounded", `{"data":{"limit":0.05,"limit_remaining":0.05,"limit_reset":null,"label":"must-not-return"}}`, 200, true},
		{"partly-used", `{"data":{"limit":0.05,"limit_remaining":0.01,"limit_reset":null}}`, 200, true},
		{"case-alias", `{"data":{"Limit":5,"limit":0.05,"limit_remaining":0.05,"limit_reset":null}}`, 200, false},
		{"deep", `{"data":{"limit":0.05,"limit_remaining":0.05,"limit_reset":null},"extra":` + strings.Repeat("[", 34) + "0" + strings.Repeat("]", 34) + `}`, 200, false},
		{"duplicate", `{"data":{"limit":5,"limit":0.05,"limit_remaining":0.05,"limit_reset":null}}`, 200, false},
		{"trailing", `{"data":{"limit":0.05,"limit_remaining":0.05,"limit_reset":null}} {}`, 200, false},
		{"unlimited", `{"data":{"limit":null,"limit_remaining":null,"limit_reset":null}}`, 200, false},
		{"oversized-cap", `{"data":{"limit":5,"limit_remaining":5,"limit_reset":null}}`, 200, false},
		{"resettable", `{"data":{"limit":0.05,"limit_remaining":0.05,"limit_reset":"daily"}}`, 200, false},
		{"missing-reset", `{"data":{"limit":0.05,"limit_remaining":0.05}}`, 200, false},
		{"spent", `{"data":{"limit":0.05,"limit_remaining":0,"limit_reset":null}}`, 200, false},
		{"invalid", `{"data":{"limit":0.01,"limit_remaining":0.05,"limit_reset":null}}`, 200, false},
		{"unauthorized", `{"error":"secret-key-must-not-return"}`, 401, false},
		{"oversize", strings.Repeat("x", 16385), 200, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer synthetic" {
					t.Error("unexpected preflight request")
				}
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer s.Close()
			e := verifyKeyLimit(context.Background(), "synthetic", .05, s.Client(), s.URL)
			if (e == nil) != tt.ok || calls != 1 {
				t.Fatal(e, calls)
			}
			if e != nil && (strings.Contains(e.Error(), "synthetic") || strings.Contains(e.Error(), "must-not-return")) {
				t.Fatal("private response leaked")
			}
		})
	}
}

func TestSeparateKeyExposurePolicyDoesNotRaiseRunBudget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"limit":0.50,"limit_remaining":0.50,"limit_reset":null}}`)
	}))
	defer server.Close()
	if verifyKeyLimit(context.Background(), "synthetic", .05, server.Client(), server.URL) == nil {
		t.Fatal("legacy guard silently raised")
	}
	if err := verifyKeyLimit(context.Background(), "synthetic", .50, server.Client(), server.URL); err != nil {
		t.Fatal(err)
	}
	policy := KeyLimitPolicy{MaxRunUSD: .05, MaxKeyRemainingUSD: .50}
	if policy.MaxRunUSD != .05 {
		t.Fatal("key exposure became spending approval")
	}
	for _, ceiling := range []float64{-.1, .01} {
		if _, err := PrepareOpenRouterKeyWithPolicy(context.Background(), "", "NEVER_CONFIGURED_TEST_KEY", KeyLimitPolicy{MaxRunUSD: .05, MaxKeyRemainingUSD: ceiling}); err == nil {
			t.Fatal("invalid exposure policy accepted")
		}
	}
}
