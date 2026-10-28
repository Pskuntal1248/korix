package localapi

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActionTimelinePairingAndUncertainCoverage(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tool-actions.jsonl")
	at := "2026-10-28T10:00:00Z"
	rows := []gateway.Action{{Sequence: 1, Tool: "set_env", Stage: "started", At: at}, {Sequence: 2, Tool: "http_get", Stage: "started", At: at}, {Sequence: 2, Tool: "http_get", Stage: "ended", Status: 200, OutputBytes: 12, At: at}, {Sequence: 1, Tool: "set_env", Stage: "ended", Status: 502, At: at}, {Sequence: 3, Tool: "restart_service", Stage: "started", At: at}}
	write := func(rows []gateway.Action) {
		t.Helper()
		raw := []byte{}
		for _, row := range rows {
			b, _ := json.Marshal(row)
			raw = append(raw, b...)
			raw = append(raw, '\n')
		}
		if e := os.WriteFile(p, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(rows)
	view, e := readActionTimeline(dir)
	if e != nil || !view.Available || !view.Correlated || view.RecordedRows != 5 || view.Completed != 2 || view.Uncertain != 1 || len(view.Calls) != 3 || view.Calls[0].Status != 502 || view.Calls[2].Outcome != "uncertain" {
		t.Fatal(view, e)
	}
	for _, mode := range []string{"orphan", "duplicate-start", "duplicate-end", "tool-mismatch", "reversed-time", "bad-status", "bad-stage", "bad-size", "bad-time"} {
		t.Run(mode, func(t *testing.T) {
			bad := append([]gateway.Action(nil), rows...)
			switch mode {
			case "orphan":
				bad = bad[1:]
			case "duplicate-start":
				bad[1] = bad[0]
			case "duplicate-end":
				bad = append(bad, bad[2])
			case "tool-mismatch":
				bad[2].Tool = "set_env"
			case "reversed-time":
				bad[2].At = "2026-10-27T10:00:00Z"
			case "bad-status":
				bad[2].Status = 0
			case "bad-stage":
				bad[2].Stage = "SECRET"
			case "bad-size":
				bad[2].OutputBytes = -1
			case "bad-time":
				bad[2].At = "SECRET"
			}
			write(bad)
			if _, e := readActionTimeline(dir); e == nil {
				t.Fatal(mode)
			}
		})
	}
	write([]gateway.Action{{Tool: "get_env", Stage: "ended", Status: 200, At: at}})
	view, e = readActionTimeline(dir)
	if e != nil || view.Correlated || len(view.Calls) != 0 || view.Completed != 0 {
		t.Fatal("legacy guessed pairing", view, e)
	}
	os.WriteFile(p, []byte(`{"sequence":1`), 0600)
	if _, e = readActionTimeline(dir); e == nil {
		t.Fatal("truncated accepted")
	}
	os.Remove(p)
	view, e = readActionTimeline(dir)
	if e != nil || view.Available || view.Correlated {
		t.Fatal("missing fabricated", view, e)
	}
	os.WriteFile(filepath.Join(dir, "private.json"), []byte("SECRET"), 0600)
	os.Symlink("private.json", p)
	if _, e = readActionTimeline(dir); e == nil {
		t.Fatal("symlink read")
	}
}
func TestTerminalActionAPIReopensAndWithholdsPayloads(t *testing.T) {
	for _, state := range []string{"running", "passed", "failed", "cancelled", "interrupted"} {
		t.Run(state, func(t *testing.T) {
			s := api(t)
			id := "run-12345678"
			s.Service.Store.Create(runstore.Record{ID: id})
			s.Service.Store.Update(id, func(r *runstore.Record) error { r.State = state; return nil })
			dir, _ := s.Service.Store.Directory(id)
			raw := `{"sequence":1,"tool":"set_env","stage":"started","occurred_at":"2026-10-28T10:00:00Z","arguments":"SECRET","output":"SECRET","service":"SECRET"}` + "\n"
			os.WriteFile(filepath.Join(dir, "tool-actions.jsonl"), []byte(raw), 0600)
			w := req(s, "GET", "/v1/runs/"+id+"/actions", "", "Bearer test-token", "")
			if state == "running" {
				if w.Code != 409 {
					t.Fatal(w.Code)
				}
				return
			}
			if w.Code != 200 || strings.Contains(w.Body.String(), "SECRET") {
				t.Fatal(w.Code, w.Body.String())
			}
			var out ActionTimeline
			if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Uncertain != 1 || out.Completed != 0 {
				t.Fatal(out)
			}
			ex := req(s, "GET", "/v1/runs/"+id+"/export", "", "Bearer test-token", "")
			var exported HistoryExport
			if ex.Code != 200 || json.Unmarshal(ex.Body.Bytes(), &exported) != nil || exported.Actions == nil || exported.Actions.Uncertain != 1 || strings.Contains(ex.Body.String(), "SECRET") {
				t.Fatal(ex.Code, ex.Body.String())
			}
			if w := req(s, "GET", "/v1/runs/"+id+"/actions", "", "", ""); w.Code != 401 {
				t.Fatal(w.Code)
			}
			os.WriteFile(filepath.Join(dir, "tool-actions.jsonl"), []byte(`{"sequence":1`), 0600)
			if w := req(s, "GET", "/v1/runs/"+id+"/actions", "", "Bearer test-token", ""); w.Code != 409 {
				t.Fatal(w.Code)
			}
		})
	}
}

func TestKilledActionWriterLeavesUncertainAfterServiceReopen(t *testing.T) {
	if os.Getenv("KORIX_ACTION_HELPER") == "1" {
		f, e := os.OpenFile(os.Getenv("KORIX_ACTION_PATH"), os.O_CREATE|os.O_WRONLY, 0600)
		if e != nil {
			os.Exit(3)
		}
		_, e = f.WriteString(`{"sequence":1,"tool":"restart_service","stage":"started","occurred_at":"2026-10-28T10:00:00Z"}` + "\n")
		if e != nil || f.Sync() != nil {
			os.Exit(4)
		}
		f.Close()
		for {
			time.Sleep(time.Second)
		}
	}
	root := t.TempDir()
	st, e := runstore.Open(root)
	if e != nil {
		t.Fatal(e)
	}
	id := "run-12345678"
	if e = st.Create(runstore.Record{ID: id}); e != nil {
		t.Fatal(e)
	}
	st.Update(id, func(r *runstore.Record) error { r.State = "running"; return nil })
	dir, _ := st.Directory(id)
	p := filepath.Join(dir, "tool-actions.jsonl")
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilledActionWriterLeavesUncertainAfterServiceReopen$")
	cmd.Env = append(os.Environ(), "KORIX_ACTION_HELPER=1", "KORIX_ACTION_PATH="+p)
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(p)
		if strings.HasSuffix(string(b), "\n") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("writer unavailable")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = cmd.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	cmd.Wait()
	st.Close()
	st, e = runstore.Open(root)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	svc, e := execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	s := &Server{Service: svc, Token: "test-token", Host: "127.0.0.1:8080"}
	w := req(s, "GET", "/v1/runs/"+id+"/actions", "", "Bearer test-token", "")
	var view ActionTimeline
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Completed != 0 || view.Uncertain != 1 || !view.Correlated {
		t.Fatal(w.Code, w.Body.String())
	}
	row, _ := st.Get(id)
	if row.State != "interrupted" || row.Cleanup != "unknown" {
		t.Fatal(row)
	}
}
