package execution

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunCancelDurableHistory(t *testing.T) {
	root := t.TempDir()
	store, _ := runstore.Open(root)
	s, _ := New(store)
	started := make(chan struct{})
	r, e := s.Start("sample", "key", func(c context.Context, id, dir string, emit Emit) (json.RawMessage, error) {
		close(started)
		emit("phase.started", map[string]string{"phase": "setup"})
		<-c.Done()
		emit("phase.ended", map[string]string{"phase": "teardown", "status": "ok"})
		return json.RawMessage(`{"passed":false,"scored":false}`), nil
	})
	if e != nil {
		t.Fatal(e)
	}
	<-started
	if _, e = s.Start("other", "other", func(context.Context, string, string, Emit) (json.RawMessage, error) { return nil, nil }); e != ErrBusy {
		t.Fatal(e)
	}
	same, e := s.Start("sample", "key", func(context.Context, string, string, Emit) (json.RawMessage, error) { return nil, nil })
	if e != nil || same.ID != r.ID {
		t.Fatal(same, e)
	}
	if e = s.Cancel(r.ID); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e = s.Wait(ctx); e != nil {
		t.Fatal(e)
	}
	store.Close()
	store, _ = runstore.Open(root)
	r, e = store.Get(r.ID)
	if e != nil || r.State != "cancelled" || !r.CancelRequested || r.Cleanup != "complete" {
		t.Fatal(r, e)
	}
	ev, e := store.Events(r.ID, 0)
	if e != nil || len(ev) < 5 {
		t.Fatal(ev, e)
	}
}
func TestMissingResultNeverPasses(t *testing.T) {
	store, _ := runstore.Open(t.TempDir())
	s, _ := New(store)
	r, e := s.Start("test", "key", func(context.Context, string, string, Emit) (json.RawMessage, error) { return nil, nil })
	if e != nil {
		t.Fatal(e)
	}
	s.Wait(context.Background())
	r, e = store.Get(r.ID)
	if e != nil || r.State != "unscored" || r.Cleanup != "unknown" {
		t.Fatal(r, e)
	}
}
func TestNoCleanupEvidenceCannotBecomePass(t *testing.T) {
	st, _ := runstore.Open(t.TempDir())
	defer st.Close()
	s, _ := New(st)
	r, e := s.Start("test", "key", func(context.Context, string, string, Emit) (json.RawMessage, error) {
		return json.RawMessage(`{"passed":true,"scored":true}`), nil
	})
	if e != nil {
		t.Fatal(e)
	}
	s.Wait(context.Background())
	r, e = st.Get(r.ID)
	if e != nil || r.State != "unscored" || r.Cleanup != "unknown" {
		t.Fatal(r, e)
	}
}
func TestIdempotencySurvivesServiceRestart(t *testing.T) {
	st, _ := runstore.Open(t.TempDir())
	defer st.Close()
	s, _ := New(st)
	fn := func(context.Context, string, string, Emit) (json.RawMessage, error) { return nil, nil }
	r, e := s.Start("test", "key", fn)
	if e != nil {
		t.Fatal(e)
	}
	s.Wait(context.Background())
	s, e = New(st)
	if e != nil {
		t.Fatal(e)
	}
	same, e := s.Start("test", "key", fn)
	if e != nil || same.ID != r.ID {
		t.Fatal(same, e)
	}
}
func TestExecutorPanicRetainedAsInterrupted(t *testing.T) {
	st, _ := runstore.Open(t.TempDir())
	defer st.Close()
	s, _ := New(st)
	r, e := s.Start("test", "key", func(context.Context, string, string, Emit) (json.RawMessage, error) {
		panic("private output must not leak")
	})
	if e != nil {
		t.Fatal(e)
	}
	s.Wait(context.Background())
	r, e = st.Get(r.ID)
	if e != nil || r.State != "interrupted" || r.Cleanup != "unknown" {
		t.Fatal(r, e)
	}
}
func TestResultFileJoinsTypedEvidence(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "result.json"), []byte(`{"passed":true}`), 0600)
	os.WriteFile(filepath.Join(d, "model-usage.json"), []byte(`{"calls":1,"cost_complete":false}`), 0600)
	os.WriteFile(filepath.Join(d, "tool-actions.jsonl"), []byte("{\"tool\":\"submit\",\"stage\":\"ended\"}\n"), 0600)
	b, e := ResultFile(d)
	if e != nil || !strings.Contains(string(b), `"model_usage"`) || !strings.Contains(string(b), `"tool_actions"`) {
		t.Fatal(string(b), e)
	}
	os.WriteFile(filepath.Join(d, "tool-actions.jsonl"), []byte(`{"tool":`), 0600)
	if _, e = ResultFile(d); e == nil {
		t.Fatal("partial evidence accepted")
	}
}
