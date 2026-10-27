package llmbroker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func cfg(u string) Config {
	return Config{Endpoint: u, Model: "m", KeyEnv: "KORIX_TEST_KEY", AllowLoopbackHTTP: true}
}

func TestCompleteSendsPinnedModelAndKeyAndBoundsReply(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k-123")
	var auth, body string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		b := make([]byte, 400)
		n, _ := r.Body.Read(b)
		body = string(b[:n])
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"` + strings.Repeat("a", 100) + `"}}]}`))
	}))
	defer ts.Close()
	c := cfg(ts.URL)
	c.MaxReply = 10
	b, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	out, err := b.Complete(context.Background(), "hi")
	if err != nil || len(out) != 10 {
		t.Fatalf("%q %v", out, err)
	}
	if auth != "Bearer k-123" || !strings.Contains(body, `"model":"m"`) || !strings.Contains(body, `"stream":false`) {
		t.Fatalf("auth %q body %q", auth, body)
	}
}

func TestRedirectIsNotFollowedAndKeyNotInErrors(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k-secret-999")
	other := false
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { other = true }))
	defer evil.Close()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL, http.StatusFound)
	}))
	defer ts.Close()
	b, _ := New(cfg(ts.URL))
	_, err := b.Complete(context.Background(), "hi")
	if err == nil || other || strings.Contains(err.Error(), "k-secret-999") {
		t.Fatalf("err %v followed %v", err, other)
	}
}

func TestProviderErrorBodyIsNotEchoed(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		w.Write([]byte("quota detail for account X"))
	}))
	defer ts.Close()
	b, _ := New(cfg(ts.URL))
	_, err := b.Complete(context.Background(), "hi")
	if err == nil || strings.Contains(err.Error(), "account X") || !strings.Contains(err.Error(), "429") {
		t.Fatalf("%v", err)
	}
}

func TestNewRefusesUnsafeConfig(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	for name, c := range map[string]Config{
		"http remote":  {Endpoint: "http://example.com/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY"},
		"http no flag": {Endpoint: "http://127.0.0.1:1/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY"},
		"creds in url": {Endpoint: "https://u:p@example.com/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY"},
		"no model":     {Endpoint: "https://example.com/v1", KeyEnv: "KORIX_TEST_KEY"},
		"empty key":    {Endpoint: "https://example.com/v1", Model: "m", KeyEnv: "KORIX_UNSET_X"},
	} {
		if _, err := New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
