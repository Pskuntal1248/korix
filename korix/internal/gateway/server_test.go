package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeExec struct {
	env      map[string]string
	setKey   string
	setValue string
	err      error
}

func (f *fakeExec) Env(context.Context) (map[string]string, error) { return f.env, f.err }
func (f *fakeExec) SetEnv(_ context.Context, k, v string) (string, error) {
	f.setKey, f.setValue = k, v
	return "app recreated.", f.err
}

const tok = "tok-abcdef"

func newSrv(t *testing.T, tools ...string) (*Server, *fakeExec, *[]string) {
	t.Helper()
	p, err := NewPolicy(tools, nil, Limits{CallTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	fe := &fakeExec{env: map[string]string{"APP_MODE": "broken", "DB_URL": "postgres://u:pw@h/db", "API_KEY": "sk-secret", "KORIX_X": "1", "PLAIN": "x"}}
	var lines []string
	return &Server{Policy: p, Token: tok, Exec: fe, VisibleEnv: map[string]bool{"APP_MODE": true, "DB_URL": true}, Audit: func(l string) { lines = append(lines, l) }}, fe, &lines
}

func post(h http.Handler, token, body string) (*httptest.ResponseRecorder, Response) {
	r := httptest.NewRequest(http.MethodPost, "/v1/call", bytes.NewBufferString(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var resp Response
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w, resp
}

func TestServerNeedsTheRunToken(t *testing.T) {
	s, _, lines := newSrv(t, "get_env", "submit")
	for _, tk := range []string{"", "wrong", tok + "x"} {
		w, _ := post(s.Handler(), tk, `{"tool":"get_env"}`)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("token %q: got %d", tk, w.Code)
		}
	}
	if strings.Contains(strings.Join(*lines, "\n"), "wrong") || strings.Contains(strings.Join(*lines, "\n"), tok) {
		t.Error("a token leaked into the audit")
	}
}

func TestGetEnvIsDefaultDenyAndHidesCredentials(t *testing.T) {
	s, _, _ := newSrv(t, "get_env", "submit")
	w, resp := post(s.Handler(), tok, `{"tool":"get_env"}`)
	if w.Code != 200 || !resp.OK {
		t.Fatalf("%d %+v", w.Code, resp)
	}
	for _, want := range []string{"APP_MODE=broken", "DB_URL=<hidden: looks like it contains credentials>", "(2 other variables set; names and values hidden)"} {
		if !strings.Contains(resp.Output, want) {
			t.Errorf("missing %q in:\n%s", want, resp.Output)
		}
	}
	for _, leak := range []string{"sk-secret", "pw@", "KORIX_X", "API_KEY", "PLAIN"} {
		if strings.Contains(resp.Output, leak) {
			t.Errorf("leaked %q:\n%s", leak, resp.Output)
		}
	}
}

func TestSetEnvDoesNotEchoValueOrAuditIt(t *testing.T) {
	s, fe, lines := newSrv(t, "set_env", "submit")
	_, resp := post(s.Handler(), tok, `{"tool":"set_env","args":{"key":"APP_MODE","value":"hunter2-value"}}`)
	if !resp.OK || fe.setKey != "APP_MODE" || fe.setValue != "hunter2-value" {
		t.Fatalf("%+v %+v", resp, fe)
	}
	if strings.Contains(resp.Output, "hunter2-value") || strings.Contains(strings.Join(*lines, "\n"), "hunter2-value") {
		t.Error("value echoed or audited")
	}
	w, _ := post(s.Handler(), tok, `{"tool":"set_env","args":{"key":"KORIX_TOKEN","value":"x"}}`)
	if w.Code != http.StatusForbidden {
		t.Errorf("reserved name got %d", w.Code)
	}
}

func TestToolsOutsideTheAllowlistAreRefused(t *testing.T) {
	s, _, _ := newSrv(t, "get_env", "submit")
	for _, tool := range []string{"shell", "set_env", "nope"} {
		w, _ := post(s.Handler(), tok, `{"tool":"`+tool+`","args":{"command":"id"}}`)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s got %d", tool, w.Code)
		}
	}
}

func TestAllowedButUnbuiltToolSaysSo(t *testing.T) {
	s, _, _ := newSrv(t, "shell", "submit")
	w, resp := post(s.Handler(), tok, `{"tool":"shell","args":{"command":"id"}}`)
	if w.Code != http.StatusNotImplemented || !strings.Contains(resp.Error, "not implemented") {
		t.Fatalf("%d %+v", w.Code, resp)
	}
}

func TestSubmitAndCloseEndAccess(t *testing.T) {
	s, _, _ := newSrv(t, "get_env", "submit")
	if _, r := post(s.Handler(), tok, `{"tool":"submit"}`); !r.OK || !s.Submitted() {
		t.Fatal("submit failed")
	}
	if w, _ := post(s.Handler(), tok, `{"tool":"get_env"}`); w.Code != http.StatusGone {
		t.Errorf("after submit got %d", w.Code)
	}
	s2, _, _ := newSrv(t, "get_env", "submit")
	s2.Close()
	if w, _ := post(s2.Handler(), tok, `{"tool":"get_env"}`); w.Code != http.StatusGone {
		t.Errorf("after close got %d", w.Code)
	}
}

func TestMalformedAndOversizedBodiesAreRejected(t *testing.T) {
	s, _, _ := newSrv(t, "get_env", "submit")
	for _, b := range []string{`not json`, `{"tool":"get_env","extra":1}`, `{"tool":"get_env","args":{"x":"` + strings.Repeat("a", 1<<20) + `"}}`} {
		if w, _ := post(s.Handler(), tok, b); w.Code != http.StatusBadRequest {
			t.Errorf("got %d for %.30q", w.Code, b)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/v1/call", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET got %d", w.Code)
	}
}

func TestExecutorFailureIsReportedWithoutSuccess(t *testing.T) {
	s, fe, _ := newSrv(t, "get_env", "submit")
	fe.err = errors.New("docker exploded")
	w, resp := post(s.Handler(), tok, `{"tool":"get_env"}`)
	if w.Code != http.StatusBadGateway || resp.OK {
		t.Fatalf("%d %+v", w.Code, resp)
	}
}

func TestCallBudgetBoundsAMutationLoop(t *testing.T) {
	p, _ := NewPolicy([]string{"set_env", "submit"}, nil, Limits{MaxCalls: 3, CallTimeout: time.Second})
	fe := &fakeExec{}
	s := &Server{Policy: p, Token: tok, Exec: fe}
	for i := 0; i < 3; i++ {
		if w, _ := post(s.Handler(), tok, `{"tool":"set_env","args":{"key":"A","value":"b"}}`); w.Code != 200 {
			t.Fatalf("call %d got %d", i, w.Code)
		}
	}
	if w, _ := post(s.Handler(), tok, `{"tool":"set_env","args":{"key":"A","value":"b"}}`); w.Code != http.StatusTooManyRequests {
		t.Fatalf("over budget got %d", w.Code)
	}
	// Malformed and refused requests count too.
	s2 := &Server{Policy: p, Token: tok, Exec: &fakeExec{}}
	for i := 0; i < 3; i++ {
		post(s2.Handler(), tok, `{"tool":"shell"}`)
	}
	if w, _ := post(s2.Handler(), tok, `{"tool":"set_env","args":{"key":"A","value":"b"}}`); w.Code != http.StatusTooManyRequests {
		t.Fatalf("refused calls must count, got %d", w.Code)
	}
}

func TestToolFailureDoesNotLeakTheCauseToTheAgent(t *testing.T) {
	s, fe, lines := newSrv(t, "get_env", "submit")
	fe.err = errors.New("docker run: exit 1: /Users/parth/secret/path and DB_HOST=internal")
	_, resp := post(s.Handler(), tok, `{"tool":"get_env"}`)
	if strings.Contains(resp.Error, "/Users") || strings.Contains(resp.Error, "DB_HOST") {
		t.Fatalf("cause leaked to the agent: %q", resp.Error)
	}
	if !strings.Contains(strings.Join(*lines, "\n"), "/Users/parth") {
		t.Error("the operator audit should keep the cause")
	}
}

func TestStreamHonoursTheBudgetAndMalformedLines(t *testing.T) {
	p, _ := NewPolicy([]string{"get_env", "submit"}, nil, Limits{MaxCalls: 2, CallTimeout: time.Second})
	s := &Server{Policy: p, Exec: &fakeExec{env: map[string]string{}}}
	in := strings.NewReader("garbage\n{\"tool\":\"get_env\"}\n{\"tool\":\"get_env\"}\n")
	var out bytes.Buffer
	if err := s.ServeStream(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], "bad request line") || !strings.Contains(lines[2], "budget") {
		t.Fatalf("%q", lines)
	}
}
func TestStructuredActionEvidenceFailureStopsMutation(t *testing.T) {
	s, fe, _ := newSrv(t, "set_env")

	var events []Action
	s.Record = func(a Action) error { events = append(events, a); return errors.New("disk full") }
	code, _ := s.Do(context.Background(), Request{Tool: "set_env", Args: map[string]string{"key": "APP_MODE", "value": "SECRET"}})
	if code != 500 || len(events) != 1 || fe.setKey != "" {
		t.Fatal(code, events)
	}
	b, _ := json.Marshal(events)
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "APP_MODE") {
		t.Fatal("argument leaked")
	}
}

type restartFake struct {
	fakeExec
	restarts int
}

func (e *restartFake) RestartApp(context.Context) (string, error) {
	e.restarts++
	return "current state retained", nil
}
func TestScopedRestartTool(t *testing.T) {
	p, _ := NewPolicy([]string{ToolRestartApp, ToolSubmit}, nil, Limits{})
	e := &restartFake{}
	s := &Server{Policy: p, Exec: e}
	if code, r := s.Do(context.Background(), Request{Tool: ToolRestartApp, Args: map[string]string{"target": "other"}}); code != 403 || r.OK || e.restarts != 0 {
		t.Fatal(code, r)
	}
	if code, r := s.Do(context.Background(), Request{Tool: ToolRestartApp}); code != 200 || !r.OK || e.restarts != 1 {
		t.Fatal(code, r)
	}
	s.Do(context.Background(), Request{Tool: ToolSubmit})
	if code, _ := s.Do(context.Background(), Request{Tool: ToolRestartApp}); code != 410 || e.restarts != 1 {
		t.Fatal(code)
	}
}

type servicesFake struct {
	fakeExec
	calls []string
}

func (e *servicesFake) ServiceStatus(_ context.Context, id string) (string, error) {
	e.calls = append(e.calls, "status:"+id)
	return `{"running":false}`, nil
}
func (e *servicesFake) RestartService(_ context.Context, id string) (string, error) {
	e.calls = append(e.calls, "restart:"+id)
	return "running", nil
}
func TestGraphServiceGrantNeverWidensToAnyService(t *testing.T) {
	p, _ := NewPolicy([]string{ToolServiceStatus, ToolRestartService, ToolSubmit}, nil, Limits{})
	e := &servicesFake{}
	s := &Server{Policy: p, Exec: e, AllowedServices: map[string]bool{"db": true}}
	for _, r := range []Request{{Tool: ToolServiceStatus, Args: map[string]string{"service": "production"}}, {Tool: ToolRestartService, Args: map[string]string{"service": "db", "command": "shell"}}, {Tool: ToolRestartService, Args: map[string]string{"service": "../db"}}} {
		if code, _ := s.Do(context.Background(), r); code != 403 || len(e.calls) != 0 {
			t.Fatal(code, e.calls)
		}
	}
	for _, tool := range []string{ToolServiceStatus, ToolRestartService} {
		if code, r := s.Do(context.Background(), Request{Tool: tool, Args: map[string]string{"service": "db"}}); code != 200 || !r.OK {
			t.Fatal(code, r)
		}
	}
	if strings.Join(e.calls, ",") != "status:db,restart:db" {
		t.Fatal(e.calls)
	}
	s.Close()
	if code, _ := s.Do(context.Background(), Request{Tool: ToolRestartService, Args: map[string]string{"service": "db"}}); code != 410 || len(e.calls) != 2 {
		t.Fatal(code)
	}
}

func TestPrivateTrajectoryStartDurableBeforeEffectAndEndBeforeReply(t *testing.T) {
	s, e, _ := newSrv(t, "set_env")
	rows := []TraceEvent{}
	s.Trace = func(row TraceEvent) error {
		rows = append(rows, row)
		if row.Stage == "started" && e.setKey != "" {
			t.Fatal("effect before trajectory")
		}
		return nil
	}
	code, r := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "APP_MODE", "value": "synthetic-private-value"}})
	if code != 200 || !r.OK || len(rows) != 2 || rows[0].Request.Args["value"] != "synthetic-private-value" || rows[1].Response.Output == "" {
		t.Fatal(code, r, rows)
	}
	for _, stage := range []string{"started", "ended"} {
		s, e, _ = newSrv(t, "set_env")
		s.Trace = func(row TraceEvent) error {
			if row.Stage == stage {
				return errors.New("disk full")
			}
			return nil
		}
		code, r = s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "A", "value": "B"}})
		if code != 500 || r.OK {
			t.Fatal(code, r)
		}
		if stage == "started" && e.setKey != "" {
			t.Fatal("effect despite missing evidence")
		}
	}
}
func TestPrivateTrajectoryDoesNotRecordDeniedCalls(t *testing.T) {
	s, _, _ := newSrv(t, "submit")
	hits := 0
	s.Trace = func(TraceEvent) error { hits++; return nil }
	s.Do(context.Background(), Request{Tool: "shell", Args: map[string]string{"command": "unapproved"}})
	if hits != 0 {
		t.Fatal("denied content retained", hits)
	}
}

func (e *servicesFake) ServiceLogs(_ context.Context, id string) (string, error) {
	e.calls = append(e.calls, "logs:"+id)
	return `{"text":"dependency stopped","truncated":false}`, nil
}
func TestServiceLogsScopeNoCallerFlagsAndClosure(t *testing.T) {
	p, _ := NewPolicy([]string{ToolServiceLogs, ToolSubmit}, nil, Limits{})
	e := &servicesFake{}
	s := &Server{Policy: p, Exec: e, AllowedServices: map[string]bool{"db": true}}
	for _, a := range []map[string]string{{"service": "other"}, {"service": "../db"}, {"service": "db", "tail": "all"}, {"service": "db", "follow": "true"}, {"service": "db", "container": "host"}} {
		if code, _ := s.Do(context.Background(), Request{Tool: ToolServiceLogs, Args: a}); code != 403 || len(e.calls) != 0 {
			t.Fatal(code, e.calls)
		}
	}
	if code, r := s.Do(context.Background(), Request{Tool: ToolServiceLogs, Args: map[string]string{"service": "db"}}); code != 200 || !strings.Contains(r.Output, "dependency stopped") {
		t.Fatal(code, r)
	}
	s.Close()
	if code, _ := s.Do(context.Background(), Request{Tool: ToolServiceLogs, Args: map[string]string{"service": "db"}}); code != 410 || len(e.calls) != 1 {
		t.Fatal(code, e.calls)
	}
}

func (e *servicesFake) SetServiceEnv(_ context.Context, id, k, v string) (string, error) {
	e.calls = append(e.calls, "config:"+id+":"+k)
	return "recreated", nil
}
func TestServiceEnvNeedsExactServiceAndKeyGrant(t *testing.T) {
	p, _ := NewPolicy([]string{ToolSetServiceEnv}, nil, Limits{})
	e := &servicesFake{}
	s := &Server{Policy: p, Exec: e, AllowedServices: map[string]bool{"db": true}, ServiceEnvKeys: map[string]map[string]bool{"db": {"MODE": true}}}
	for _, a := range []map[string]string{{"service": "db", "key": "OTHER", "value": "v"}, {"service": "api", "key": "MODE", "value": "v"}, {"service": "db", "key": "MODE", "value": "v", "command": "shell"}, {"service": "db", "key": "KORIX_X", "value": "v"}} {
		if code, _ := s.Do(context.Background(), Request{Tool: ToolSetServiceEnv, Args: a}); code != 403 || len(e.calls) != 0 {
			t.Fatal(code, e.calls)
		}
	}
	r := Request{Tool: ToolSetServiceEnv, Args: map[string]string{"service": "db", "key": "MODE", "value": "private-value"}}
	if code, resp := s.Do(context.Background(), r); code != 200 || strings.Contains(resp.Output, "private-value") {
		t.Fatal(code, resp)
	}
	if strings.Contains(Audit(r), "private-value") || strings.Contains(Audit(r), "MODE") {
		t.Fatal(Audit(r))
	}
	row := RetainedTrace(TraceEvent{Tool: ToolSetServiceEnv, Request: &r})
	if row.Request.Args["value"] != "<withheld>" || r.Args["value"] != "private-value" {
		t.Fatal(row, r)
	}
	if got := RetentionText(`{"name":"set_service_env","arguments":"{\"service\":\"db\",\"key\":\"MODE\",\"value\":\"private-value\"}"}`); strings.Contains(got, "private-value") {
		t.Fatal(got)
	}
}
