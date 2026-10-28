package ackwork

import (
	"context"

	"github.com/Pskuntal1248/korix/internal/dataseed"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFreshReadTypedRowsAndBounds(t *testing.T) {
	p, e := dataseed.Parse(strings.NewReader(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT"}],"rows":[[1,"seed"],[2,"fresh"]]}]}`))
	if e != nil {
		t.Fatal(e)
	}
	plan := Plan{Config: Config{Timing: "after-repair", ReadPath: "/records"}, Combined: p}
	for _, test := range []struct {
		body string
		ok   bool
	}{{`[[2,"fresh"],[1,"seed"]]`, true}, {`[[1,"seed"],[2,"fresh"]]`, true}, {`[[1,"seed"],[1,"seed"]]`, false}, {`[[1,"seed"],["2","fresh"]]`, false}, {`[[1,"seed"]]`, false}, {`[[1,"seed"],[2,"fresh"],[3,"extra"]]`, false}, {`{"a":1,"a":2}`, false}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/records" {
				t.Error(r.URL)
			}
			w.Write([]byte(test.body))
		}))
		e := VerifyFreshRead(context.Background(), plan, srv.URL)
		srv.Close()
		if (e == nil) != test.ok {
			t.Fatal(test, e)
		}
	}
	for _, path := range []string{"", "//evil.test", "https://evil.test", "/r?a=1", "/r#f", "/a/../b", "/r%2fmore", "/r\\x"} {
		if ValidateFreshRead(Config{ReadPath: path}) == nil {
			t.Fatal(path)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "http://example.invalid", 302) }))
	defer srv.Close()
	if VerifyFreshRead(context.Background(), plan, srv.URL) == nil {
		t.Fatal("redirect passed")
	}
}
