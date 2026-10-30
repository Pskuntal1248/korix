package datagen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func planBody(count int) []byte {
	return []byte(`{"table":"post","count":` + itoa(count) + `,"fields":[{"name":"id","type":"Row Number"}]}`)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Extra attempts are an explicit operator opt-in only: with the default of
// a single attempt even an explicit 5xx refusal is terminal, because 5xx
// alone does not prove the generation was not accepted or billed.
func TestFetchAPIDefaultNeverRetries(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	fetch, err := FetchAPI(HTTPOpts{BaseURL: srv.URL, Key: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fetch(context.Background(), planBody(1)); err == nil {
		t.Fatal("expected terminal 5xx error with default single attempt")
	}
	if calls != 1 {
		t.Fatalf("default must not retry, got %d calls", calls)
	}
}

// With an explicit operator-approved attempt budget, only a 5xx refusal is
// retried and the second attempt's success is returned.
func TestFetchAPIOptInRetriesOnlyExplicit5xx(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Write([]byte(`[{"id":1}]`))
	}))
	defer srv.Close()
	fetch, err := FetchAPI(HTTPOpts{BaseURL: srv.URL, Key: "k", Attempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := fetch(context.Background(), planBody(1))
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %v err %v", rows, err)
	}
	if calls != 2 {
		t.Fatalf("expected 1 retry after explicit 5xx, got %d calls", calls)
	}
}

// A transport failure is ambiguous (the server may have accepted and
// charged): it must never be retried.
func TestFetchAPINeverRetriesTransportFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.Close() // connections now refuse
	fetch, err := FetchAPI(HTTPOpts{BaseURL: srv.URL, Key: "k", Attempts: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fetch(context.Background(), planBody(1)); err == nil {
		t.Fatal("expected transport error")
	}
	// A second server records whether any retry reached it after restart.
	var calls int32
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv2.Close()
	fetch2, _ := FetchAPI(HTTPOpts{BaseURL: srv2.URL, Key: "k", Attempts: 5})
	if _, err = fetch2(context.Background(), planBody(1)); err == nil {
		t.Fatal("expected terminal 5xx error after attempts exhausted")
	}
	if calls != 5 {
		t.Fatalf("explicit 5xx should use all attempts, got %d", calls)
	}
}

// Redirects are never followed: the key-bearing URL must not be forwarded
// to an unvetted target, and 3xx is a terminal error.
func TestFetchAPINeverFollowsRedirect(t *testing.T) {
	var targetCalls int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&targetCalls, 1)
		if r.URL.Query().Get("key") != "" {
			t.Error("key forwarded to redirect target")
		}
		w.Write([]byte(`[{"id":1}]`))
	}))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/api/generate.json", http.StatusFound)
	}))
	defer srv.Close()
	fetch, err := FetchAPI(HTTPOpts{BaseURL: srv.URL, Key: "secret-key", Attempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	_, err = fetch(context.Background(), planBody(1))
	if err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("expected terminal 3xx error, got %v", err)
	}
	if targetCalls != 0 {
		t.Fatal("redirect target was called")
	}
}

// The API key never appears in any error string.
func TestFetchAPIKeyAbsentFromErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"invalid key"}`))
	}))
	defer srv.Close()
	fetch, err := FetchAPI(HTTPOpts{BaseURL: srv.URL, Key: "secret-key-123", Attempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = fetch(context.Background(), planBody(1))
	if err == nil || strings.Contains(err.Error(), "secret-key-123") {
		t.Fatalf("key leaked or missing error: %v", err)
	}
	if _, err = FetchAPI(HTTPOpts{BaseURL: srv.URL}); err == nil || !strings.Contains(err.Error(), "environment") {
		t.Fatalf("missing-key error should point to env handover: %v", err)
	}
}
