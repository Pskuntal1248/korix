package gateway

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

type httpServicesFake struct {
	*fakeExec
	calls         int
	service, path string
}

func (f *httpServicesFake) ServiceHTTPGet(_ context.Context, id, p string) (string, error) {
	f.calls++
	f.service = id
	f.path = p
	return `{"status":503,"body":"dependency operation unavailable"}`, nil
}
func TestServiceHTTPObservationScopeAndPath(t *testing.T) {
	p, e := NewPolicy([]string{ToolServiceHTTPGet}, nil, Limits{})
	if e != nil {
		t.Fatal(e)
	}
	f := &httpServicesFake{fakeExec: &fakeExec{}}
	s := &Server{Policy: p, Exec: f, AllowedServices: map[string]bool{"db": true}}
	cases := []struct {
		args map[string]string
		want int
	}{
		{map[string]string{"service": "db", "path": "/operation?limit=1"}, 200},
		{map[string]string{"service": "api", "path": "/"}, http.StatusForbidden},
		{map[string]string{"service": "db", "path": "https://outside.invalid/"}, http.StatusForbidden},
		{map[string]string{"service": "db", "path": "//outside.invalid/"}, http.StatusForbidden},
		{map[string]string{"service": "db", "path": "/ok#hidden"}, http.StatusForbidden},
		{map[string]string{"service": "db", "path": "/\r\nheader"}, http.StatusForbidden},
		{map[string]string{"service": "db", "path": "/", "headers": "private"}, http.StatusForbidden},
		{map[string]string{"service": "../host", "path": "/"}, http.StatusForbidden},
		{map[string]string{"service": "db", "path": "/" + strings.Repeat("x", 2048)}, http.StatusForbidden},
	}
	for _, tt := range cases {
		code, _ := s.Do(context.Background(), Request{Tool: ToolServiceHTTPGet, Args: tt.args})
		if code != tt.want {
			t.Fatal(tt.args, code)
		}
	}
	if f.calls != 1 || f.service != "db" || f.path != "/operation?limit=1" {
		t.Fatal(f)
	}
	if strings.Contains(Audit(Request{Tool: ToolServiceHTTPGet, Args: map[string]string{"service": "private-db", "path": "/private-record"}}), "private") {
		t.Fatal("audit leaked path/service")
	}
}
