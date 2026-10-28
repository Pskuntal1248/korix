package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/failure"
	"testing"
)

type invariantFake struct {
	*fakeBackend
	calls      int
	change     bool
	unreadable bool
}

func (f *invariantFake) VerifyRuntimeInvariants(context.Context) (RuntimeInvariants, error) {
	f.calls++
	if f.calls > 2 && f.unreadable {
		return RuntimeInvariants{}, errors.New("unreadable")
	}
	return RuntimeInvariants{Checked: true, Passed: !(f.calls > 2 && f.change), Scope: "test"}, nil
}
func TestHealthyRepairCannotPassChangedOrUnreadableInvariants(t *testing.T) {
	for _, mode := range []string{"same", "changed", "unreadable"} {
		t.Run(mode, func(t *testing.T) {
			f := &invariantFake{fakeBackend: newFake(), change: mode == "changed", unreadable: mode == "unreadable"}
			l, _ := led(t)
			res, e := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
			if mode == "same" {
				if e != nil || !res.Passed || res.RuntimeInvariants == nil {
					t.Fatal(res, e)
				}
			} else if mode == "changed" {
				if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" || res.Class != failure.App {
					t.Fatal(res, e)
				}
			} else {
				if e == nil || res.Scored || res.Passed || res.Reason != "runtime_invariants_unverifiable" {
					t.Fatal(res, e)
				}
			}
			if f.torndown.Load() != 1 {
				t.Fatal("cleanup skipped")
			}
		})
	}
}
