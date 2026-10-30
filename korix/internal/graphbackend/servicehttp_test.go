package graphbackend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dockercli"
)

func TestServiceHTTPResolvesOnlyDeclaredServiceNoRedirect(t *testing.T) {
	root, s := fixture(t, model)
	externalCalls := 0
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { externalCalls++ }))
	defer external.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "primary") }))
	defer api.Close()
	db := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			return
		case "/redirect":
			http.Redirect(w, r, external.URL, 302)
		case "/large":
			fmt.Fprint(w, strings.Repeat("x", 9000))
		default:
			w.WriteHeader(503)
			fmt.Fprint(w, "dependency")
		}
	}))
	defer db.Close()
	b := NewOS("run-12345678", root, pol())
	b.Exec = func(c context.Context, a ...string) (string, error) {
		if a[0] == "container" || a[0] == "image" {
			if a[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		if a[0] == "inspect" {
			return `[{"State":{"Running":true}}]`, nil
		}
		if a[0] == "port" {
			u := api.URL
			if strings.HasSuffix(a[1], "-db") {
				u = db.URL
			}
			return strings.TrimPrefix(u, "http://"), nil
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	out, e := b.ServiceHTTPGet(context.Background(), "db", "/operation")
	if e != nil || !strings.Contains(out, "dependency") || !strings.Contains(out, "503") || strings.Contains(out, "primary") {
		t.Fatal(out, e)
	}
	out, e = b.ServiceHTTPGet(context.Background(), "db", "/redirect")
	if e != nil || !strings.Contains(out, "302") || externalCalls != 0 {
		t.Fatal(out, e, externalCalls)
	}
	out, e = b.ServiceHTTPGet(context.Background(), "db", "/large")
	if e != nil || !strings.Contains(out, `"truncated":true`) || len(out) > 8300 {
		t.Fatal(len(out), e)
	}
	for _, id := range []string{"outside", "http://host", "../db"} {
		if _, e = b.ServiceHTTPGet(context.Background(), id, "/"); e == nil {
			t.Fatal(id)
		}
	}
	if _, e = b.ServiceHTTPGet(context.Background(), "db", external.URL); e == nil {
		t.Fatal("absolute URL accepted")
	}
}
