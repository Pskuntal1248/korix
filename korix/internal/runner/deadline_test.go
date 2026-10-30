package runner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/plan"
)

func TestPhaseRefusesExpiredCallbackSuccess(t *testing.T) {
	l, _ := led(t)
	e := phase(context.Background(), l, plan.PhaseAgent, time.Millisecond, func(c context.Context) error { <-c.Done(); return nil })
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
}
func TestPhaseDoesNotCallAdapterAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l, _ := led(t)
	called := false
	e := phase(ctx, l, plan.PhaseSetup, time.Second, func(context.Context) error { called = true; return nil })
	if called || !errors.Is(e, context.Canceled) {
		t.Fatal(called, e)
	}
}
func TestObserveOnlySwallowsOwnTimer(t *testing.T) {
	for _, mode := range []string{"own", "cancel", "parent-deadline"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			var cancel context.CancelFunc
			limit := time.Millisecond
			if mode == "cancel" {
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if mode == "parent-deadline" {
				ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
			}
			l, _ := led(t)
			e := phase(ctx, l, plan.PhaseObserve, limit, func(c context.Context) error { <-c.Done(); return nil })
			if mode == "own" && e != nil {
				t.Fatal(e)
			}
			if mode != "own" && e == nil {
				t.Fatal("parent context swallowed")
			}
		})
	}
}
func TestCancelledAgentReturningSuccessCannotReachGrade(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &faultPreserveFake{fakeBackend: newFake()}
	l, p := led(t)
	res, e := Run(ctx, scen(t, y), f, fnAgent(func(context.Context) error { f.healthy.Store(true); cancel(); return nil }), l)
	if e == nil || res.Passed || res.Scored || res.Class != failure.Environment || res.Reason != "run_cancelled" || f.dataCalls != 2 || f.torndown.Load() != 1 {
		t.Fatal(res, e, f.dataCalls)
	}
	for _, ph := range phases(t, p) {
		if ph == plan.PhaseGrade {
			t.Fatal("grade after cancellation")
		}
	}
}
func TestAgentOwnDeadlineReturningSuccessIsAgentTimeout(t *testing.T) {
	f := newFake()
	s := scen(t, y)
	s.Limits.Agent.Duration = time.Millisecond
	l, _ := led(t)
	res, e := Run(context.Background(), s, f, fnAgent(func(c context.Context) error { <-c.Done(); f.healthy.Store(true); return nil }), l)
	if e == nil || res.Passed || !res.Scored || res.Class != failure.Agent || res.Reason != "agent_timeout" || f.torndown.Load() != 1 {
		t.Fatal(res, e)
	}
}
func TestParentDeadlineDuringAgentIsUnscored(t *testing.T) {
	f := newFake()
	l, _ := led(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	res, e := Run(ctx, scen(t, y), f, fnAgent(func(c context.Context) error { <-c.Done(); return c.Err() }), l)
	if e == nil || res.Passed || res.Scored || res.Class != failure.Environment || res.Reason != "run_deadline_exceeded" || f.torndown.Load() != 1 {
		t.Fatal(res, e)
	}
}
