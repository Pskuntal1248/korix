package experiment

import (
	"context"
	"errors"
	"fmt"
)

// Feedback is intentionally closed-vocabulary. No evaluator check name,
// expected response, reference diagnosis, hidden fault or grading text crosses
// into the agent. Detailed evidence belongs in the controller-side report.
type Feedback string

const (
	FeedbackNone         Feedback = ""
	FeedbackRepairFailed Feedback = "repair_not_verified"
)

type AttemptResult struct {
	AttemptID string `json:"attempt_id"`
	Passed    bool   `json:"passed"`
	Verified  bool   `json:"verified"`
}

type LoopReport struct {
	Attempts []AttemptResult `json:"attempts"`
	Passed   bool            `json:"passed"`
	Stop     string          `json:"stop"`
}

// LoopHooks are controller-owned. Reset must restore the same baseline,
// reinject the same fault, and independently confirm it manifested. Agent
// must build a fresh host/phase state and evidence directory for AttemptID,
// attaching every broker to the provided SAME aggregate ledger. Evaluate
// must apply all independent grading/preservation checks, not agent claims.
// No further attempt is made if reset/evaluation cannot be verified.
type LoopHooks struct {
	Reset    func(context.Context, string) error
	Agent    func(context.Context, string, Feedback, *Ledger) error
	Evaluate func(context.Context, string) (AttemptResult, error)
	Record   func(AttemptResult) error
}

// RunLoop orchestrates bounded attempts under one experiment-owned ledger.
// It does not infer a reset implementation for a backend or authorize runs.
// A caller lacking a verified reset/evaluator must not enable retries.
func RunLoop(ctx context.Context, identity string, maxAttempts int, budget *Ledger, h LoopHooks) (LoopReport, error) {
	var report LoopReport
	if !attemptID.MatchString(identity) || len(identity) > 50 || maxAttempts < 1 || maxAttempts > 100 || budget == nil || h.Reset == nil || h.Agent == nil || h.Evaluate == nil || h.Record == nil {
		return report, errors.New("repair loop requires bounded attempts, shared ledger and complete controller hooks")
	}
	feedback := FeedbackNone
	for n := 1; n <= maxAttempts; n++ {
		if err := ctx.Err(); err != nil {
			report.Stop = "cancelled"
			return report, err
		}
		id := fmt.Sprintf("%s-a%03d", identity, n)
		if err := budget.BeginAttempt(id); err != nil {
			report.Stop = "attempt_already_consumed"
			return report, err
		}
		if err := budget.Step(); err != nil {
			report.Stop = "budget_stop"
			return report, err
		}
		if err := h.Reset(ctx, id); err != nil {
			report.Stop = "reset_unverified"
			return report, err
		}
		if err := budget.Step(); err != nil {
			report.Stop = "budget_stop"
			return report, err
		}
		if err := h.Agent(ctx, id, feedback, budget); err != nil {
			report.Stop = "agent_execution_error"
			return report, err
		}
		if err := budget.Step(); err != nil {
			report.Stop = "budget_stop"
			return report, err
		}
		result, err := h.Evaluate(ctx, id)
		if err != nil || !result.Verified {
			report.Stop = "evaluation_unverified"
			if err == nil {
				err = errors.New("evaluation unverified")
			}
			return report, err
		}
		// The controller owns the identity; an adapter cannot redirect artifacts.
		result.AttemptID = id
		if err := h.Record(result); err != nil {
			report.Stop = "evidence_unavailable"
			return report, err
		}
		report.Attempts = append(report.Attempts, result)
		if result.Passed {
			report.Passed = true
			report.Stop = "verified_repair"
			return report, nil
		}
		feedback = FeedbackRepairFailed
	}
	report.Stop = "attempt_limit"
	return report, nil
}
