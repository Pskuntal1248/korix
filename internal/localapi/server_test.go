package localapi

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"net/http/httptest"
	"strings"
	"testing"
)

func api(t *testing.T) *Server {
	t.Helper()
	st, _ := runstore.Open(t.TempDir())
	svc, _ := execution.New(st)
	return &Server{Service: svc, Token: "test-token", Host: "127.0.0.1:8080", Origin: "http://localhost:3000", Experiments: []Experiment{{ID: "test", Available: true}}, Execute: map[string]execution.Execute{"test": func(c context.Context, id, dir string, emit execution.Emit) (json.RawMessage, error) {
		emit("phase.started", map[string]string{"phase": "setup"})
		return json.RawMessage(`{"passed":true,"scored":true}`), nil
	}}}
}
func req(s *Server, method, path, body, auth, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(body))
	r.Header.Set("Authorization", auth)
	r.Header.Set("Origin", origin)
	r.Header.Set("Idempotency-Key", "key")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestAuthOriginHostAndNoRawCommands(t *testing.T) {
	s := api(t)
	if w := req(s, "GET", "/v1/runs", "", "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := req(s, "GET", "/v1/runs", "", "Bearer test-token", "https://evil.invalid"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	s.Host = "different"
	if w := req(s, "GET", "/v1/runs", "", "Bearer test-token", ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	s.Host = "127.0.0.1:8080"
	if w := req(s, "POST", "/v1/runs", `{"experiment_id":"test","command":"rm"}`, "Bearer test-token", ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
}
func TestStartHistoryDetailResultAndReplay(t *testing.T) {
	s := api(t)
	w := req(s, "POST", "/v1/runs", `{"experiment_id":"test"}`, "Bearer test-token", "")
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var r runstore.Record
	json.Unmarshal(w.Body.Bytes(), &r)
	s.Service.Wait(context.Background())
	for _, path := range []string{"/v1/runs", "/v1/runs/" + r.ID, "/v1/runs/" + r.ID + "/result", "/v1/runs/" + r.ID + "/events?after_seq=1"} {
		w = req(s, "GET", path, "", "Bearer test-token", "")
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "test-token") {
			t.Fatal("token leaked")
		}
	}
}
func TestRawEvidenceWithheldFromBrowser(t *testing.T) {
	s := api(t)
	s.Execute["test"] = func(c context.Context, id, dir string, emit execution.Emit) (json.RawMessage, error) {
		return json.RawMessage(`{"passed":false,"scored":false,"cleanup_error":"SECRET","injections":[{"evidence":"SECRET"}],"verdict":{"passed":false,"results":[{"detail":"SECRET"}]}}`), nil
	}
	w := req(s, "POST", "/v1/runs", `{"experiment_id":"test"}`, "Bearer test-token", "")
	var r runstore.Record
	json.Unmarshal(w.Body.Bytes(), &r)
	s.Service.Wait(context.Background())
	for _, path := range []string{"/v1/runs/" + r.ID, "/v1/runs/" + r.ID + "/result"} {
		w = req(s, "GET", path, "", "Bearer test-token", "")
		if strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("raw private content leaked", w.Body.String())
		}
	}
}
