package llmbroker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func compatClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func catalogServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("catalog read must never carry the key")
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
}

func TestModelToolSupportAccepted(t *testing.T) {
	ts := catalogServer(t, 200, `{"data":[{"id":"openai/gpt-4o-mini","supported_parameters":["tools","max_tokens"]}]}`)
	defer ts.Close()
	if err := VerifyModelToolSupport(context.Background(), "openai/gpt-4o-mini", compatClient(), ts.URL); err != nil {
		t.Fatal(err)
	}
}

func TestModelWithoutToolsRefused(t *testing.T) {
	ts := catalogServer(t, 200, `{"data":[{"id":"some/model","supported_parameters":["max_tokens"]}]}`)
	defer ts.Close()
	err := VerifyModelToolSupport(context.Background(), "some/model", compatClient(), ts.URL)
	if err == nil || !strings.Contains(err.Error(), "tool") {
		t.Fatalf("expected tool-support refusal, got %v", err)
	}
}

func TestModelAbsentFromCatalogRefused(t *testing.T) {
	ts := catalogServer(t, 200, `{"data":[{"id":"other/model","supported_parameters":["tools"]}]}`)
	defer ts.Close()
	err := VerifyModelToolSupport(context.Background(), "some/model", compatClient(), ts.URL)
	if err == nil || !strings.Contains(err.Error(), "not in the provider catalog") {
		t.Fatalf("expected absence refusal, got %v", err)
	}
}

func TestCatalogFailureRefusesClosed(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{500, `{}`}, {200, `not json`}, {200, `{}`},
	} {
		ts := catalogServer(t, tc.status, tc.body)
		err := VerifyModelToolSupport(context.Background(), "some/model", compatClient(), ts.URL)
		ts.Close()
		if err == nil {
			t.Fatalf("status %d body %q must refuse closed", tc.status, tc.body)
		}
	}
}
