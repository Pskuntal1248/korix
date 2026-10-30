package llmbroker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAmbiguousProviderReceiptsStopBeforeActionAndRetry(t *testing.T) {
	for name, receipt := range map[string]string{
		"case alias cost":  `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"Cost":0.9,"cost":0.0001}}`,
		"case alias usage": `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"Usage":{"cost":0.9},"usage":{"cost":0.0001}}`,
		"duplicate cost":   `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.9,"cost":0.0001}}`,
		"duplicate usage":  `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.9},"usage":{"cost":0.0001}}`,
		"multiple choices": `{"choices":[{"message":{"role":"assistant","content":"one"}},{"message":{"role":"assistant","content":"two"}}],"usage":{"cost":0.0001}}`,
		"overflow tokens":  `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"cost":0.0001,"prompt_tokens":9223372036854775807,"completion_tokens":9223372036854775807}}`,
	} {
		t.Run(name, func(t *testing.T) {
			hits := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++; fmt.Fprint(w, receipt) }))
			defer server.Close()
			c := cfg(server.URL)
			c.ResolvedKey = "fixture"
			b, err := New(c)
			if err != nil {
				t.Fatal(err)
			}
			l := openTestLedger(1, 10)
			b.SetExperimentLedger(l, "attempt-01")
			for i := 0; i < 2; i++ {
				if out, e := b.Complete(context.Background(), "task"); e == nil || out != "" {
					t.Fatal("ambiguous receipt accepted", out, e)
				}
			}
			if hits != 1 || b.Usage().CostComplete {
				t.Fatal("unknown billing retried or called complete", hits, b.Usage())
			}
			if stopped, _ := l.Closed(); !stopped {
				t.Fatal("aggregate allowance remained open")
			}
		})
	}
}
func TestConfirmedPerRunOverageRetainsEvidenceButStopsWithoutLedger(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"must not execute"}}],"usage":{"cost":0.06,"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer server.Close()
	c := cfg(server.URL)
	c.MaxRunUSD = .05
	c.ResolvedKey = "fixture"
	b, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if out, e := b.Complete(context.Background(), "task"); e == nil || out != "" {
			t.Fatal("overage response accepted", out, e)
		}
	}
	u := b.Usage()
	if hits != 1 || !u.CostComplete || u.ReportedUSD != .06 || !u.TokensComplete || u.TotalTokens == nil || *u.TotalTokens != 15 {
		t.Fatal("confirmed overage evidence lost or retried", hits, u)
	}
}
