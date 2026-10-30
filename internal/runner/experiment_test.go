package runner

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

type attemptClose struct {
	l      *ledger.Ledger
	closed *int
}

func (c attemptClose) Close() error { *c.closed++; return c.l.Close() }

var _ io.Closer = attemptClose{}

func expBudget(t *testing.T) *experiment.Ledger {
	l, e := experiment.OpenPersistedLedger("exp", experiment.Budget{MaxUSD: .05, MaxCalls: 10, MaxTokens: 1000, MaxSteps: 100, MaxSeconds: 60}, time.Now(), filepath.Join(t.TempDir(), "budget.json"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	return l
}
func TestExperimentActualLifecycleRetriesFreshBackendAndSharedBudget(t *testing.T) {
	budget := expBudget(t)
	var backends []*fakeBackend
	var ids []string
	var feedbacks []experiment.Feedback
	closed := 0
	recorded := 0
	factory := func(ctx context.Context, id string, feedback experiment.Feedback, shared *experiment.Ledger) (AttemptResources, error) {
		if shared != budget {
			t.Fatal("budget changed")
		}
		ids = append(ids, id)
		feedbacks = append(feedbacks, feedback)
		b := newFake()
		backends = append(backends, b)
		l, e := ledger.Open(filepath.Join(t.TempDir(), "l.jsonl"), id)
		if e != nil {
			t.Fatal(e)
		}
		a := fnAgent(func(c context.Context) error {
			r, e := shared.Reserve(id, .01, 10)
			if e != nil {
				return e
			}
			if e = shared.Settle(r, .01, 10); e != nil {
				return e
			}
			if len(backends) == 2 {
				b.healthy.Store(true)
			}
			return nil
		})
		return AttemptResources{FreshIdentity: id, Backend: b, Agent: a, Evidence: l, Close: attemptClose{l, &closed}, VerifyReset: fakeResetVerified}, nil
	}
	report, e := RunExperiment(context.Background(), scen(t, y), "exp", 3, budget, factory, func(a ExperimentAttempt) error {
		recorded++
		if a.Result == nil {
			t.Fatal("missing result")
		}
		return nil
	})
	if e != nil || !report.Passed || len(report.Attempts) != 2 || recorded != 2 || closed != 2 {
		t.Fatalf("%+v %v closed %d recorded %d", report, e, closed, recorded)
	}
	if ids[0] == ids[1] || feedbacks[0] != experiment.FeedbackNone || feedbacks[1] != experiment.FeedbackRepairFailed {
		t.Fatal(ids, feedbacks)
	}
	for _, b := range backends {
		if b.torndown.Load() != 1 || len(b.injected) != 1 {
			t.Fatal("incomplete lifecycle")
		}
	}
	if budget.Remaining().MaxCalls != 8 {
		t.Fatal("budget reset")
	}
}
func TestExperimentStopsAndRecordsUnverifiedLifecycle(t *testing.T) {
	budget := expBudget(t)
	created, closed, records := 0, 0, 0
	factory := func(_ context.Context, id string, _ experiment.Feedback, _ *experiment.Ledger) (AttemptResources, error) {
		created++
		b := newFake()
		b.noop = true
		l, e := ledger.Open(filepath.Join(t.TempDir(), "l"), "r")
		if e != nil {
			t.Fatal(e)
		}
		return AttemptResources{id, b, fnAgent(func(context.Context) error { return nil }), l, attemptClose{l, &closed}, fakeResetVerified}, nil
	}
	r, e := RunExperiment(context.Background(), scen(t, y), "exp", 3, budget, factory, func(a ExperimentAttempt) error { records++; return nil })
	if e == nil || r.Passed || created != 1 || closed != 1 || records != 1 {
		t.Fatalf("%+v %v %d %d %d", r, e, created, closed, records)
	}
}
func TestExperimentRecordFailureNeverRetries(t *testing.T) {
	budget := expBudget(t)
	created, closed := 0, 0
	factory := func(_ context.Context, id string, _ experiment.Feedback, _ *experiment.Ledger) (AttemptResources, error) {
		created++
		b := newFake()
		l, e := ledger.Open(filepath.Join(t.TempDir(), "l"), "r")
		if e != nil {
			t.Fatal(e)
		}
		return AttemptResources{id, b, fnAgent(func(context.Context) error { return nil }), l, attemptClose{l, &closed}, fakeResetVerified}, nil
	}
	r, e := RunExperiment(context.Background(), scen(t, y), "exp", 3, budget, factory, func(ExperimentAttempt) error { return errors.New("disk") })
	if e == nil || r.Stop != "evidence_unavailable" || created != 1 || closed != 1 {
		t.Fatal(r, e, created, closed)
	}
}

func TestExperimentBudgetExhaustionStillRunsTeardown(t *testing.T) {
	b, e := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 10, MaxTokens: 1000, MaxSteps: 4, MaxSeconds: 60}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	f := newFake()
	closed := 0
	factory := func(_ context.Context, id string, _ experiment.Feedback, _ *experiment.Ledger) (AttemptResources, error) {
		l, e := ledger.Open(filepath.Join(t.TempDir(), "l"), id)
		if e != nil {
			t.Fatal(e)
		}
		return AttemptResources{id, f, fnAgent(func(context.Context) error { t.Fatal("agent should not start after exhaustion"); return nil }), l, attemptClose{l, &closed}, fakeResetVerified}, nil
	}
	r, e := RunExperiment(context.Background(), scen(t, y), "exp", 3, b, factory, func(ExperimentAttempt) error { return nil })
	if e == nil || r.Passed || f.torndown.Load() != 1 || closed != 1 {
		t.Fatal(r, e, f.torndown.Load(), closed)
	}
}

// Unit fixture only: no production reset proof is implied by this callback.
func fakeResetVerified(context.Context, Backend) error { return nil }

func TestExperimentMissingOrFailedResetNeverInjectsOrStartsAgent(t *testing.T) {
	for _, missing := range []bool{true, false} {
		budget := expBudget(t)
		f := newFake()
		closed := 0
		verified := 0
		records := 0
		factory := func(_ context.Context, id string, _ experiment.Feedback, _ *experiment.Ledger) (AttemptResources, error) {
			l, err := ledger.Open(filepath.Join(t.TempDir(), "l"), id)
			if err != nil {
				t.Fatal(err)
			}
			res := AttemptResources{FreshIdentity: id, Backend: f, Agent: fnAgent(func(context.Context) error { t.Fatal("agent started before reset proof"); return nil }), Evidence: l, Close: attemptClose{l, &closed}}
			if !missing {
				res.VerifyReset = func(context.Context, Backend) error {
					verified++
					return errors.New("reset runtime/source/data mismatch")
				}
			}
			return res, nil
		}
		r, err := RunExperiment(context.Background(), scen(t, y), "exp", 2, budget, factory, func(ExperimentAttempt) error { records++; return nil })
		if err == nil || r.Passed || closed != 1 || len(f.injected) != 0 {
			t.Fatal(r, err, closed, f.injected)
		}
		if missing {
			if verified != 0 || records != 0 {
				t.Fatal("missing verifier got lifecycle")
			}
		} else if verified != 1 || records != 1 || f.torndown.Load() != 1 {
			t.Fatal("failed proof lost evidence/cleanup", verified, records, f.torndown.Load())
		}
	}
}

type scenarioInspectBackend struct {
	*fakeBackend
	want string
	t    *testing.T
}

func (b scenarioInspectBackend) Setup(c context.Context, s *scenario.Scenario) error {
	if s.Checks[0].Path != b.want {
		b.t.Fatal("factory mutation reached lifecycle", s.Checks[0].Path)
	}
	return b.fakeBackend.Setup(c, s)
}

func TestExperimentFreezesOwnerScenarioBeforeFactoryMutation(t *testing.T) {
	budget := expBudget(t)
	s := scen(t, y)
	closed := 0
	created := 0
	original := s.Checks[0].Path
	factory := func(_ context.Context, id string, _ experiment.Feedback, _ *experiment.Ledger) (AttemptResources, error) {
		created++
		s.Checks[0].Path = "/caller-mutated-after-start"
		f := newFake()
		l, err := ledger.Open(filepath.Join(t.TempDir(), "l"), id)
		if err != nil {
			t.Fatal(err)
		}
		agent := fnAgent(func(context.Context) error { f.healthy.Store(true); return nil })
		return AttemptResources{FreshIdentity: id, Backend: scenarioInspectBackend{f, original, t}, Agent: agent, Evidence: l, Close: attemptClose{l, &closed}, VerifyReset: fakeResetVerified}, nil
	}
	r, err := RunExperiment(context.Background(), s, "exp", 2, budget, factory, func(ExperimentAttempt) error { return nil })
	if err != nil || !r.Passed || created != 1 || closed != 1 {
		t.Fatal(r, err, created, closed)
	}
	if s.Checks[0].Path == original {
		t.Fatal("test did not mutate source scenario")
	}
}

func TestExperimentRestartCannotReuseAttemptNamespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	allowance := experiment.Budget{MaxUSD: .05, MaxCalls: 10, MaxTokens: 1000, MaxSteps: 100, MaxSeconds: 60}
	first, err := experiment.OpenPersistedLedger("exp", allowance, time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err = first.BeginAttempt("exp-a001"); err != nil {
		t.Fatal(err)
	}
	first.Close()
	second, err := experiment.OpenPersistedLedger("exp", allowance, time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	called := false
	r, err := RunExperiment(context.Background(), scen(t, y), "exp", 3, second, func(context.Context, string, experiment.Feedback, *experiment.Ledger) (AttemptResources, error) {
		called = true
		return AttemptResources{}, nil
	}, func(ExperimentAttempt) error { called = true; return nil })
	if err == nil || called || r.Stop != "attempt_already_consumed" {
		t.Fatal(r, err, called)
	}
}

func TestExperimentFactoryReceivesAggregateDeadlineAndClosesFailedResources(t *testing.T) {
	budget := expBudget(t)
	closed := 0
	factoryCalls := 0
	factory := func(c context.Context, id string, _ experiment.Feedback, _ *experiment.Ledger) (AttemptResources, error) {
		factoryCalls++
		deadline, ok := c.Deadline()
		if !ok || time.Until(deadline) > 60*time.Second {
			t.Fatal("factory not aggregate bounded")
		}
		l, err := ledger.Open(filepath.Join(t.TempDir(), "l"), id)
		if err != nil {
			t.Fatal(err)
		}
		return AttemptResources{Close: attemptClose{l, &closed}}, errors.New("factory partial preparation failed")
	}
	r, err := RunExperiment(context.Background(), scen(t, y), "exp", 2, budget, factory, func(ExperimentAttempt) error { t.Fatal("record after failed factory"); return nil })
	if err == nil || factoryCalls != 1 || closed != 1 || r.Stop != "factory_failed" {
		t.Fatal(r, err, factoryCalls, closed)
	}
}
