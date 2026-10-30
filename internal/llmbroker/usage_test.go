package llmbroker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProviderTokenEvidenceKeepsUnknownDifferentFromZero(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "fake")
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		tokens := `,"prompt_tokens":0,"completion_tokens":0`
		if calls == 2 {
			tokens = ""
		}
		if calls == 3 {
			tokens = `,"prompt_tokens":12,"completion_tokens":7`
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.0001%s}}`, tokens)
	}))
	defer server.Close()
	broker, e := New(cfg(server.URL))
	if e != nil {
		t.Fatal(e)
	}
	initial := broker.Usage()
	if initial.InputTokens != nil || initial.TokenMeasuredCalls != 0 {
		t.Fatal("invented initial measurement")
	}
	for index := 1; index <= 3; index++ {
		if _, e := broker.Complete(context.Background(), "task"); e != nil {
			t.Fatal(e)
		}
		usage := broker.Usage()
		if !usage.CostComplete || usage.Calls != index {
			t.Fatal(usage)
		}
		switch index {
		case 1:
			if usage.TotalTokens == nil || *usage.TotalTokens != 0 || !usage.TokensComplete {
				t.Fatal("explicit zero lost", usage)
			}
		case 2:
			if usage.TokensComplete || usage.TokenMeasuredCalls != 1 {
				t.Fatal("unknown became zero complete", usage)
			}
		case 3:
			if usage.TokensComplete || usage.TokenMeasuredCalls != 2 || *usage.InputTokens != 12 || *usage.OutputTokens != 7 || *usage.TotalTokens != 19 {
				t.Fatal("partial measured totals lost", usage)
			}
		}
	}
}
func TestTokenEvidenceBecomesIncompleteOnUnknownBilling(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "fake")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer server.Close()
	broker, e := New(cfg(server.URL))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = broker.Complete(context.Background(), "task"); e == nil {
		t.Fatal("unknown outcome accepted")
	}
	u := broker.Usage()
	if u.TokensComplete || u.CostComplete || u.InputTokens != nil || u.TokenMeasuredCalls != 0 || u.Calls != 1 {
		t.Fatal("unknown billed outcome became complete zero", u)
	}
}
