package runstore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDurableReopenAndRecovery(t *testing.T) {
	root := t.TempDir()
	s, e := Open(root)
	if e != nil {
		t.Fatal(e)
	}
	id := "run-123456789"
	if e = s.Create(Record{ID: id, Experiment: "sample"}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Append(id, "run.accepted", nil); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Append(id, "phase.started", map[string]string{"phase": "setup"}); e != nil {
		t.Fatal(e)
	}
	s.Close()
	s, e = Open(root)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Recover(); e != nil {
		t.Fatal(e)
	}
	r, e := s.Get(id)
	if e != nil || r.State != "interrupted" || r.Cleanup != "unknown" {
		t.Fatal(r, e)
	}
	events, e := s.Events(id, 1)
	if e != nil || len(events) != 2 || events[0].Seq != 2 {
		t.Fatal(events, e)
	}
	list, e := s.List()
	if e != nil || len(list) != 1 {
		t.Fatal(list, e)
	}
}
func TestRefuseTraversalCorruptionDuplicateAndAheadCursor(t *testing.T) {
	s, _ := Open(t.TempDir())
	if e := s.Create(Record{ID: "../escape"}); e == nil {
		t.Fatal("traversal")
	}
	id := "run-123456789"
	s.Create(Record{ID: id})
	if e := s.Create(Record{ID: id}); e == nil {
		t.Fatal("duplicate")
	}
	if _, e := s.Events(id, 3); e == nil {
		t.Fatal("ahead")
	}
	dir, _ := s.Directory(id)
	os.WriteFile(filepath.Join(dir, "events.jsonl"), []byte("{torn"), 0600)
	if _, e := s.Append(id, "test", nil); e == nil {
		t.Fatal("appended after corruption")
	}
}

func TestExclusiveStoreOwner(t *testing.T) {
	root := t.TempDir()
	s, e := Open(root)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Open(root); e == nil {
		t.Fatal("two writers")
	}
	s.Close()
	s, e = Open(root)
	if e != nil {
		t.Fatal(e)
	}
	s.Close()
}

func TestSnapshotKeepsCompleteOrderedEventsDuringAppend(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	id := "run-12345678"
	if e = s.Create(Record{ID: id}); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 40; i++ {
			if _, e := s.Append(id, "phase.started", map[string]int{"n": i}); e != nil {
				done <- e
				return
			}
		}
		done <- nil
	}()
	for i := 0; i < 40; i++ {
		r, events, e := s.Snapshot(id)
		if e != nil || r.ID != id {
			t.Fatal(r, e)
		}
		for j, ev := range events {
			if ev.Seq != uint64(j+1) || ev.RunID != id {
				t.Fatal(events)
			}
		}
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	_, events, e := s.Snapshot(id)
	if e != nil || len(events) != 40 {
		t.Fatal(len(events), e)
	}
}
