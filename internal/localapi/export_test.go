package localapi

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryExportTerminalStatesActiveAndOmissions(t *testing.T) {
	for _, state := range []string{"running", "passed", "failed", "cancelled", "interrupted", "unscored"} {
		t.Run(state, func(t *testing.T) {
			s := api(t)
			id := "run-12345678"
			if e := s.Service.Store.Create(runstore.Record{ID: id, Experiment: "test"}); e != nil {
				t.Fatal(e)
			}
			if e := s.Service.Store.Update(id, func(r *runstore.Record) error {
				r.State = state
				r.Cleanup = "unknown"
				if state == "passed" || state == "failed" {
					r.Cleanup = "complete"
					r.Result = json.RawMessage(`{"passed":false,"scored":true,"diagnosis":{"verified":true,"submitted":true,"passed":false,"reason":"diagnosis_incorrect","scope":"SECRET"},"injections":[{"evidence":"SECRET"}],"tool_actions":[{"tool":"get_env","stage":"ended","at":"2026-10-28T10:00:00Z","output_bytes":10}]}`)
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			s.Service.Store.Append(id, "phase.started", map[string]any{"phase": "SECRET", "reason": "SECRET", "event": "start", "raw": "SECRET"})
			s.Service.Store.Append(id, "raw.SECRET", map[string]string{"log": "SECRET"})
			s.Service.Store.Append(id, "run.finished", map[string]string{"state": "SECRET", "cleanup": "SECRET", "raw": "SECRET"})
			w := req(s, "GET", "/v1/runs/"+id+"/export", "", "Bearer test-token", "")
			if w.Code != 200 || strings.Contains(w.Body.String(), "SECRET") || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
				t.Fatal(w.Code, w.Body.String())
			}
			var out HistoryExport
			if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
				t.Fatal(e)
			}
			if out.Coverage.Terminal != (state != "running") || out.Coverage.EventCount != 3 || out.Coverage.LastSequence != 3 || out.Coverage.CompleteRawHistory || out.Coverage.OmittedPayloads != 1 || out.Run.RequestKey != "" {
				t.Fatal(out)
			}
			if state == "running" || state == "interrupted" {
				if out.Coverage.ResultAvailable || out.Coverage.Cleanup != "unknown" {
					t.Fatal(out)
				}
			}
		})
	}
}
func TestHistoryExportRejectsCorruptEventsAndRequiresAuth(t *testing.T) {
	s := api(t)
	id := "run-12345678"
	s.Service.Store.Create(runstore.Record{ID: id})
	dir, _ := s.Service.Store.Directory(id)
	os.WriteFile(filepath.Join(dir, "events.jsonl"), []byte(`{"seq":1`), 0600)
	if w := req(s, "GET", "/v1/runs/"+id+"/export", "", "Bearer test-token", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := req(s, "GET", "/v1/runs/"+id+"/export", "", "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	s.Service.Wait(context.Background())
}

func TestCancelledAndInterruptedLifecycleExportAfterReopen(t *testing.T) {
	for _, mode := range []string{"cancelled", "interrupted"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			st, e := runstore.Open(root)
			if e != nil {
				t.Fatal(e)
			}
			svc, e := execution.New(st)
			if e != nil {
				t.Fatal(e)
			}
			id := "run-12345678"
			if mode == "cancelled" {
				ready := make(chan struct{})
				row, e := svc.Start("test", "cancel-export", func(c context.Context, id, dir string, emit execution.Emit) (json.RawMessage, error) {
					close(ready)
					<-c.Done()
					if e := emit("phase.ended", map[string]string{"phase": "teardown", "status": "ok"}); e != nil {
						return nil, e
					}
					return json.RawMessage(`{"passed":false,"scored":false,"reason":"run_cancelled"}`), c.Err()
				})
				if e != nil {
					t.Fatal(e)
				}
				id = row.ID
				<-ready
				if e = svc.Cancel(id); e != nil {
					t.Fatal(e)
				}
				svc.Wait(context.Background())
			} else {
				st.Create(runstore.Record{ID: id, Experiment: "test"})
				st.Update(id, func(r *runstore.Record) error { r.State = "running"; return nil })
				st.Append(id, "run.started", nil)
			}
			st.Close()
			st, e = runstore.Open(root)
			if e != nil {
				t.Fatal(e)
			}
			defer st.Close()
			svc, e = execution.New(st)
			if e != nil {
				t.Fatal(e)
			}
			s := &Server{Service: svc, Token: "test-token", Host: "127.0.0.1:8080"}
			w := req(s, "GET", "/v1/runs/"+id+"/export", "", "Bearer test-token", "")
			var out HistoryExport
			if e = json.Unmarshal(w.Body.Bytes(), &out); e != nil || w.Code != 200 || out.Run.State != mode || !out.Coverage.Terminal || out.Coverage.LastSequence == 0 {
				t.Fatal(w.Code, w.Body.String(), e)
			}
			if mode == "cancelled" && (out.Coverage.Cleanup != "complete" || !out.Coverage.ResultAvailable || !out.Run.CancelRequested) {
				t.Fatal(out)
			}
			if mode == "interrupted" && (out.Coverage.Cleanup != "unknown" || out.Coverage.ResultAvailable) {
				t.Fatal(out)
			}
		})
	}
}
