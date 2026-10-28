package execution

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"strings"
	"testing"
)

func TestRuntimeReconcileRequiresInterruptedFreshAbsenceAndKeepsHistory(t *testing.T) {
	st, e := runstore.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	id := "run-interrupted-12345678"
	st.Create(runstore.Record{ID: id, Experiment: "owned"})
	st.Update(id, func(r *runstore.Record) error { r.State = "interrupted"; r.Cleanup = "unknown"; return nil })
	svc, e := New(st)
	if e != nil {
		t.Fatal(e)
	}
	digest := strings.Repeat("a", 64)
	inventory := RuntimeInventory{Digest: digest, RetainedVolumes: 1}
	unavailable := false
	svc.InspectRuntime = func(context.Context, string, string) (RuntimeInventory, error) {
		if unavailable {
			return inventory, errors.New("unavailable")
		}
		return inventory, nil
	}
	if _, e = svc.ReconcileRuntime(context.Background(), id, strings.Repeat("b", 64)); e == nil {
		t.Fatal("stale digest allowed")
	}
	inventory.Networks = 1
	if _, e = svc.ReconcileRuntime(context.Background(), id, digest); e == nil {
		t.Fatal("network remains")
	}
	inventory.Networks = 0
	if _, e = svc.ReconcileRuntime(context.Background(), id, digest); e != nil {
		t.Fatal(e)
	}
	r, _ := st.Get(id)
	if r.State != "interrupted" || r.Cleanup != "unknown" || r.RuntimeReconciliation == nil || r.RuntimeReconciliation.RetainedVolumes != 1 {
		t.Fatal(r)
	}
	fn := func(context.Context, string, string, Emit) (json.RawMessage, error) { return nil, nil }
	unavailable = true
	if _, e = svc.Start("new", "fresh", fn); e != ErrBusy {
		t.Fatal("unavailable inspector allowed", e)
	}
	unavailable = false
	if _, e = svc.Start("new", "fresh", fn); e != nil {
		t.Fatal(e)
	}
	svc.Wait(context.Background())
	if _, e = svc.ReconcileRuntime(context.Background(), "invalid", digest); e == nil {
		t.Fatal("invalid run accepted")
	}
}
