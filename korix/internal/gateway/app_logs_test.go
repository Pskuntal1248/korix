package gateway

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type appLogExec struct {
	*fakeExec
	hits int
	err  error
}

func (f *appLogExec) ServiceLogs(context.Context) (string, error) {
	f.hits++
	return `{"text":"app observation","truncated":false}`, f.err
}
func TestSingleAppLogsExplicitScopeAndNoSelectors(t *testing.T) {
	srv, base, _ := newSrv(t, ToolLogs)
	app := &appLogExec{fakeExec: base}
	srv.Exec = app
	for _, body := range []string{`{"tool":"logs","args":{"service":"other"}}`, `{"tool":"logs","args":{"follow":"true"}}`, `{"tool":"logs","args":{"tail":"100000"}}`} {
		_, response := post(srv.Handler(), tok, body)
		if response.OK || app.hits != 0 {
			t.Fatal("selector accepted", response, app.hits)
		}
	}
	_, response := post(srv.Handler(), tok, `{"tool":"logs"}`)
	if !response.OK || app.hits != 1 || !strings.Contains(response.Output, "app observation") {
		t.Fatal(response, app.hits)
	}
	app.err = errors.New("private error")
	_, response = post(srv.Handler(), tok, `{"tool":"logs"}`)
	if response.OK || strings.Contains(response.Error, "private error") {
		t.Fatal(response)
	}
	srv.Policy.Allowed[ToolLogs] = false
	_, response = post(srv.Handler(), tok, `{"tool":"logs"}`)
	if response.OK || app.hits != 2 {
		t.Fatal("undeclared logs disclosed", response, app.hits)
	}
}

func (f *appLogExec) ServiceStatus(context.Context) (string, error) {
	f.hits++
	return `{"running":true,"status":"running","exit_code":0}`, f.err
}
func TestSingleAppStatusOnlyExplicitNoSelectors(t *testing.T) {
	srv, base, _ := newSrv(t, ToolAppStatus)
	app := &appLogExec{fakeExec: base}
	srv.Exec = app
	_, response := post(srv.Handler(), tok, `{"tool":"app_status","args":{"service":"other"}}`)
	if response.OK || app.hits != 0 {
		t.Fatal(response, app.hits)
	}
	_, response = post(srv.Handler(), tok, `{"tool":"app_status"}`)
	if !response.OK || app.hits != 1 || !strings.Contains(response.Output, "running") {
		t.Fatal(response, app.hits)
	}
	srv.Policy.Allowed[ToolAppStatus] = false
	_, response = post(srv.Handler(), tok, `{"tool":"app_status"}`)
	if response.OK || app.hits != 1 {
		t.Fatal(response, app.hits)
	}
}

func (f *appLogExec) AppMetrics(context.Context) (string, error) {
	f.hits++
	return `{"cpu_percent":12.5}`, f.err
}
func TestAppMetricsExplicitNoSelectors(t *testing.T) {
	srv, base, _ := newSrv(t, ToolAppMetrics)
	app := &appLogExec{fakeExec: base}
	srv.Exec = app
	_, r := post(srv.Handler(), tok, `{"tool":"app_metrics","args":{"container":"other"}}`)
	if r.OK || app.hits != 0 {
		t.Fatal(r)
	}
	_, r = post(srv.Handler(), tok, `{"tool":"app_metrics"}`)
	if !r.OK || app.hits != 1 {
		t.Fatal(r)
	}
	srv.Policy.Allowed[ToolAppMetrics] = false
	_, r = post(srv.Handler(), tok, `{"tool":"app_metrics"}`)
	if r.OK || app.hits != 1 {
		t.Fatal(r)
	}
}
