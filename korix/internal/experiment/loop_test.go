package experiment

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func loopLedger(t *testing.T) *Ledger {
	t.Helper()
	l, e := OpenLedger(Budget{MaxUSD: .05, MaxCalls: 10, MaxTokens: 10000, MaxSteps: 100, MaxSeconds: 600}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	return l
}
func TestLoopRetriesSameBudgetFreshIDsAndBoundedFeedback(t *testing.T) {
	l := loopLedger(t)
	var events []string
	var feedbacks []Feedback
	h := LoopHooks{
		Reset: func(_ context.Context, id string) error { events = append(events, "reset:"+id); return nil },
		Agent: func(_ context.Context, id string, f Feedback, b *Ledger) error {
			if b != l {
				t.Fatal("budget reset")
			}
			feedbacks = append(feedbacks, f)
			events = append(events, "agent:"+id)
			r, e := b.Reserve(id, .01, 100)
			if e != nil {
				return e
			}
			return b.Settle(r, .01, 100)
		},
		Evaluate: func(_ context.Context, id string) (AttemptResult, error) {
			events = append(events, "eval:"+id)
			return AttemptResult{Verified: true, Passed: strings.HasSuffix(id, "002")}, nil
		},
		Record: func(r AttemptResult) error { events = append(events, "record:"+r.AttemptID); return nil },
	}
	report, e := RunLoop(context.Background(), "exp", 3, l, h)
	if e != nil || !report.Passed || len(report.Attempts) != 2 {
		t.Fatalf("%+v %v", report, e)
	}
	if feedbacks[0] != FeedbackNone || feedbacks[1] != FeedbackRepairFailed {
		t.Fatal(feedbacks)
	}
	if report.Attempts[0].AttemptID == report.Attempts[1].AttemptID {
		t.Fatal("reused artifacts")
	}
	if r := l.Remaining(); r.MaxCalls != 8 || r.MaxSteps != 92 {
		t.Fatal("shared accounting", r)
	}
	if len(events) != 8 || events[0] != "reset:exp-a001" || events[4] != "reset:exp-a002" {
		t.Fatal(events)
	}
}
func TestLoopStopsOnUnverifiedResetOrEvaluation(t *testing.T) {
	for _, mode := range []string{"reset", "evaluation", "record"} {
		t.Run(mode, func(t *testing.T) {
			agents := 0
			h := LoopHooks{Reset: func(context.Context, string) error {
				if mode == "reset" {
					return errors.New("reset uncertain")
				}
				return nil
			}, Agent: func(context.Context, string, Feedback, *Ledger) error { agents++; return nil }, Evaluate: func(context.Context, string) (AttemptResult, error) {
				return AttemptResult{Verified: mode != "evaluation"}, nil
			}, Record: func(AttemptResult) error { return errors.New("disk unavailable") }}
			report, e := RunLoop(context.Background(), "exp", 3, loopLedger(t), h)
			if e == nil || len(report.Attempts) != 0 || agents > 1 {
				t.Fatalf("unsafe continuation: %+v %v agents=%d", report, e, agents)
			}
		})
	}
}
func TestLoopUnknownBillingStopsBeforeNextReset(t *testing.T) {
	l := loopLedger(t)
	resets := 0
	h := LoopHooks{Reset: func(context.Context, string) error { resets++; return nil }, Agent: func(_ context.Context, id string, _ Feedback, b *Ledger) error {
		r, e := b.Reserve(id, .01, 100)
		if e != nil {
			return e
		}
		return b.SettleUnknown(r)
	}, Evaluate: func(context.Context, string) (AttemptResult, error) {
		t.Fatal("evaluated after unknown billing")
		return AttemptResult{}, nil
	}, Record: func(AttemptResult) error { return nil }}
	report, e := RunLoop(context.Background(), "exp", 3, l, h)
	if e == nil || report.Stop != "budget_stop" || resets != 1 {
		t.Fatalf("%+v %v", report, e)
	}
}
func TestLoopRejectsMissingHooksAndHonorsAttemptLimit(t *testing.T) {
	if _, e := RunLoop(context.Background(), "exp", 2, loopLedger(t), LoopHooks{}); e == nil {
		t.Fatal("missing hooks accepted")
	}
	calls := 0
	h := LoopHooks{Reset: func(context.Context, string) error { return nil }, Agent: func(context.Context, string, Feedback, *Ledger) error { calls++; return nil }, Evaluate: func(context.Context, string) (AttemptResult, error) { return AttemptResult{Verified: true}, nil }, Record: func(AttemptResult) error { return nil }}
	report, e := RunLoop(context.Background(), "exp", 2, loopLedger(t), h)
	if e != nil || calls != 2 || report.Stop != "attempt_limit" {
		t.Fatalf("%+v %v calls=%d", report, e, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := RunLoop(ctx, "exp", 2, loopLedger(t), h); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
