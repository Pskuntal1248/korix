package localapi

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/modelcatalog"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

type catalogFake struct{ calls int }

func (f *catalogFake) Fetch(context.Context) (modelcatalog.Snapshot, error) {
	f.calls++
	return modelcatalog.Snapshot{Provider: "openrouter", FetchedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute), Models: []modelcatalog.Model{{ID: "test/model", Name: "Test", Candidate: true}}, Total: 1}, nil
}
func TestProviderPickerAuthFiltersAndNoSecretInput(t *testing.T) {
	s := api(t)
	f := &catalogFake{}
	s.Catalog = &modelcatalog.Cache{Adapter: f}
	if w := req(s, "GET", "/v1/models?provider=openrouter", "", "", ""); w.Code != 401 || f.calls != 0 {
		t.Fatal(w.Code, f.calls)
	}
	for _, p := range []string{"/v1/providers", "/v1/credential-contract", "/v1/models?provider=openrouter&q=test&candidates_only=true"} {
		w := req(s, "GET", p, "", "Bearer test-token", "")
		if w.Code != 200 {
			t.Fatal(p, w.Code, w.Body.String())
		}
	}
	for _, p := range []string{"/v1/models?provider=openrouter&key=never", "/v1/models?provider=openrouter&provider=other"} {
		if w := req(s, "GET", p, "", "Bearer test-token", ""); w.Code != 400 {
			t.Fatal(p, w.Code)
		}
	}
	if w := req(s, "GET", "/v1/models?provider=anthropic", "", "Bearer test-token", ""); w.Code != 422 {
		t.Fatal(w.Code)
	}
	if w := req(s, "POST", "/v1/credentials", `{"key":"fake"}`, "Bearer test-token", ""); w.Code != 404 {
		t.Fatal("raw key route unexpectedly enabled", w.Code)
	}
	if w := req(s, "POST", "/v1/runs", `{"experiment_id":"test","model_id":"test/model","credential_id":"x"}`, "Bearer test-token", ""); w.Code != 400 {
		t.Fatal("selection bypassed grant", w.Code)
	}
}

func TestFaultWorkCheckpointHistorySurvivesStoreReopenWithoutPrivateContent(t *testing.T) {
	root := t.TempDir()
	store, e := runstore.Open(root)
	if e != nil {
		t.Fatal(e)
	}
	svc, e := execution.New(store)
	if e != nil {
		t.Fatal(e)
	}
	s := &Server{Service: svc, Token: "test-token", Host: "127.0.0.1:8080", Experiments: []Experiment{{ID: "test", Available: true}}, Execute: map[string]execution.Execute{"test": func(context.Context, string, string, execution.Emit) (json.RawMessage, error) {
		return json.RawMessage(privateCheckpointResult), nil
	}}}
	w := req(s, "POST", "/v1/runs", `{"experiment_id":"test"}`, "Bearer test-token", "")
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var r runstore.Record
	json.Unmarshal(w.Body.Bytes(), &r)
	svc.Wait(context.Background())
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
	store, e = runstore.Open(root)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	s.Service, e = execution.New(store)
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/v1/runs", "/v1/runs/" + r.ID, "/v1/runs/" + r.ID + "/result"} {
		w = req(s, "GET", path, "", "Bearer test-token", "")
		b := w.Body.String()
		if w.Code != 200 || (path != "/v1/runs" && (!strings.Contains(b, `"fault_work_checkpoint"`) || !strings.Contains(b, `"infrastructure_errors":1`))) || strings.Contains(b, "PRIVATE") || strings.Contains(b, "SECRET") {
			t.Fatal(path, w.Code, b)
		}
	}
}
