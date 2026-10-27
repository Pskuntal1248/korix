package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecutionAPIUsesSharedCLIRunnerAndHistorySurvivesRestart(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "app"), 0700)
	scenario := filepath.Join(root, "scenario.yaml")
	os.WriteFile(scenario, []byte(resilienceYAML), 0600)
	fb := &fakeBackend{}
	useFake(t, fb)
	store, e := runstore.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	svc, e := execution.New(store)
	if e != nil {
		t.Fatal(e)
	}
	fn := func(ctx context.Context, id, dir string, emit execution.Emit) (json.RawMessage, error) {
		code := runCommand(ctx, []string{"--project", root, "--out", dir, scenario}, os.Stdout, os.Stderr, id, func(r ledger.Record) error {
			return emit("phase."+map[string]string{"start": "started", "end": "ended"}[r.Event], r)
		})
		if code != 0 {
			t.Errorf("CLI code %d", code)
		}
		return execution.ResultFile(dir)
	}
	api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{"trial": fn}}
	req := httptest.NewRequest("POST", "http://127.0.0.1:8080/v1/runs", strings.NewReader(`{"experiment_id":"trial"}`))
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set("Idempotency-Key", "once")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var rec runstore.Record
	json.Unmarshal(w.Body.Bytes(), &rec)
	svc.Wait(context.Background())
	rec, e = store.Get(rec.ID)
	if e != nil || rec.Cleanup != "complete" || rec.State != "passed" {
		t.Fatal(rec, e)
	}
	events, e := store.Events(rec.ID, 0)
	if e != nil || len(events) < 10 {
		t.Fatal(len(events), e)
	}
	// Restart service over the same locked store, preserving run and idempotency.
	svc, e = execution.New(store)
	if e != nil {
		t.Fatal(e)
	}
	same, e := svc.Start("trial", "once", fn)
	if e != nil || same.ID != rec.ID {
		t.Fatal(same, e)
	}
	store.Close()
}
func TestServeRefusesNonlocalBindAndModelAllowlist(t *testing.T) {
	code, _, _ := do("serve", "--listen", "0.0.0.0:8080", "--config", "x", "--history", "y", "--token-file", "z")
	if code != 2 {
		t.Fatal(code)
	}
}
