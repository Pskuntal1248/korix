package localapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTestingUIHostOriginAndAPIAuth(t *testing.T) {
	s := &Server{Host: "127.0.0.1:8787", Origin: "http://127.0.0.1:8787", Token: "private-token"}
	for _, tc := range []struct {
		path, host, origin string
		want               int
	}{
		{"/", "127.0.0.1:8787", "", 200}, {"/ui/app.js", "127.0.0.1:8787", "", 200}, {"/ui/style.css", "127.0.0.1:8787", "", 200},
		{"/", "evil.example", "", 403}, {"/", "127.0.0.1:8787", "https://evil.example", 403}, {"/v1/runs", "127.0.0.1:8787", "", 401},
		{"/ui/../server.go", "127.0.0.1:8787", "", 401},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Host = tc.host
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s got%d want%d", tc.path, w.Code, tc.want)
		}
		if strings.Contains(w.Body.String(), "private-token") {
			t.Fatal("secret in static shell")
		}
		if tc.want == 200 && w.Header().Get("Content-Security-Policy") == "" {
			t.Fatal("missing CSP")
		}
	}
}

func TestTestingUIDefaultSameOriginStillRequiresBearer(t *testing.T) {
	s := &Server{Host: "127.0.0.1:8787", Token: "private-token"}
	for _, origin := range []string{"http://127.0.0.1:8787", "https://evil.example"} {
		r := httptest.NewRequest("POST", "/v1/runs", nil)
		r.Host = s.Host
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		want := 401
		if origin == "https://evil.example" {
			want = 403
		}
		if w.Code != want {
			t.Fatalf("origin%s status%d", origin, w.Code)
		}
	}
}
