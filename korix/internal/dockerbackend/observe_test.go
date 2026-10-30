package dockerbackend

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/checks"
)

func TestAppObservationNoRedirectAndBounded(t *testing.T) {
	followed := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, other.URL, 302)
			return
		}
		w.Write([]byte(strings.Repeat("x", 9000)))
	}))
	defer srv.Close()
	b := &Backend{env: &checks.Env{BaseURL: srv.URL}}
	out, err := b.HTTPGet(context.Background(), "/redirect")
	if err != nil || !strings.Contains(out, `"status":302`) || followed {
		t.Fatalf("redirect leaked: %s %v", out, err)
	}
	out, err = b.HTTPGet(context.Background(), "/")
	if err != nil || !strings.Contains(out, `"truncated":true`) || len(out) > 8500 {
		t.Fatalf("unbounded: %d %v", len(out), err)
	}
	for _, p := range []string{other.URL, "//127.0.0.1/", "relative", "/x#fragment"} {
		if _, err = b.HTTPGet(context.Background(), p); err == nil {
			t.Fatal("unsafe path", p)
		}
	}
}
