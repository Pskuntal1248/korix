package llmbroker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSafeProviderFailureClassification(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"error":{"metadata":{"error_type":"not_found"},"message":"private prompt key-secret"}}`, "not_found"},
		{`{"error":{"metadata":{"error_type":"key-secret"}}}`, "unclassified"},
		{`{"error":{"message":"No endpoints found private prompt"}}`, "reported_no_endpoints"},
		{`{"error":{"message":"No endpoints found matching your data policy secret-value"}}`, "reported_no_endpoints_data_policy"},
		{`{"error":{"message":"No endpoints found that support parameters secret-value"}}`, "reported_no_endpoints_parameters"},
		{`{"error":{"message":"No endpoints found matching provider secret-value"}}`, "reported_no_endpoints_provider"},
		{`not json key-secret`, "unclassified"},
		{strings.Repeat("x", 65537), "unclassified"},
	} {
		if got := safeProviderFailure([]byte(tc.body)); got != tc.want {
			t.Fatalf("got %s want %s", got, tc.want)
		}
	}
}

func TestProviderFailureClassNoRetryOrBodyDisclosure(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "key-secret")
	hits := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(404)
		w.Write([]byte(`{"error":{"message":"private prompt key-secret","metadata":{"error_type":"not_found","raw":"private account"}}}`))
	}))
	defer ts.Close()
	b, e := New(cfg(ts.URL))
	if e != nil {
		t.Fatal(e)
	}
	_, e = b.Complete(context.Background(), "private prompt")
	if e == nil || !strings.Contains(e.Error(), "class=not_found; billing=unknown") || strings.Contains(e.Error(), "key-secret") || strings.Contains(e.Error(), "private") {
		t.Fatalf("unsafe error %v", e)
	}
	_, _ = b.Complete(context.Background(), "again")
	if hits != 1 || b.Usage().CostComplete {
		t.Fatal("failure did not stop with unknown cost")
	}
}
