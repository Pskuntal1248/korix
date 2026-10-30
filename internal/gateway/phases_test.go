package gateway

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestPhaseInnerCallsNeverUnlockOnExhaustion(t *testing.T) {
	s, f := phaseServer(t, true)
	s.Phases = PhaseLimits{Diagnosis: PhaseBound{MaxCalls: 1}, Repair: PhaseBound{MaxCalls: 3}}
	if err := s.BeginPhases(); err != nil {
		t.Fatal(err)
	}
	if _, r := s.Do(context.Background(), Request{Tool: ToolGetEnv}); !r.OK {
		t.Fatal(r)
	}
	if code, r := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "config"}}); code != http.StatusTooManyRequests || r.OK || f.diagnosisCount() != 0 {
		t.Fatal("exhaustion unlocked phase", code, r)
	}
	if _, r := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}}); r.OK || f.setKey != "" {
		t.Fatal("exhaustion allowed mutation")
	}
	if s.BeginPhases() == nil {
		t.Fatal("clock/budget restart allowed")
	}
}
func TestPhaseTransitionStartsFreshRepairInnerAllowance(t *testing.T) {
	s, f := phaseServer(t, true)
	s.Phases = PhaseLimits{Diagnosis: PhaseBound{MaxCalls: 1}, Repair: PhaseBound{MaxCalls: 1}}
	if _, r := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "config"}}); !r.OK {
		t.Fatal(r)
	}
	if _, r := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}}); !r.OK || f.setValue != "fixed" {
		t.Fatal(r)
	}
	if code, _ := s.Do(context.Background(), Request{Tool: ToolGetEnv}); code != http.StatusTooManyRequests {
		t.Fatal("repair allowance exceeded")
	}
}
func TestPhaseDeadlineStartsAtAgentAndRestartsOnlyAtTransition(t *testing.T) {
	s, _ := phaseServer(t, true)
	now := time.Now()
	s.phaseClock = func() time.Time { return now }
	s.Phases = PhaseLimits{Diagnosis: PhaseBound{Timeout: time.Minute}, Repair: PhaseBound{Timeout: time.Second}}
	if e := s.BeginPhases(); e != nil {
		t.Fatal(e)
	}
	now = now.Add(30 * time.Second)
	if _, r := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "config"}}); !r.OK {
		t.Fatal(r)
	}
	now = now.Add(2 * time.Second)
	if code, r := s.Do(context.Background(), Request{Tool: ToolGetEnv}); code != http.StatusTooManyRequests || r.OK {
		t.Fatal("expired repair continued", code, r)
	}
}
func TestPhaseModelCapRefusesBeforeBrokerEffect(t *testing.T) {
	s, _ := phaseServer(t, true)
	s.Policy.Allowed[ToolLLM] = true
	b := &fakeBroker{}
	s.Broker = b
	s.Phases = PhaseLimits{Diagnosis: PhaseBound{MaxLLMCalls: 1}}
	req := Request{Tool: ToolLLM, Args: map[string]string{"prompt": "task"}}
	if _, r := s.Do(context.Background(), req); !r.OK {
		t.Fatal(r)
	}
	if code, r := s.Do(context.Background(), req); code != http.StatusTooManyRequests || r.OK || s.llmCalls != 1 {
		t.Fatal("model inner cap bypassed", code, r)
	}
}
func TestInvalidDiagnosisBoundsRefuseBeforeLaunch(t *testing.T) {
	s, _ := phaseServer(t, false)
	s.Phases = PhaseLimits{Diagnosis: PhaseBound{MaxCalls: 1}}
	if s.BeginPhases() == nil {
		t.Fatal("undeclared diagnosis accepted")
	}
	s.Phases = PhaseLimits{Repair: PhaseBound{MaxCalls: -1}}
	if s.BeginPhases() == nil {
		t.Fatal("negative allowance accepted")
	}
}
func TestSlowPhaseModelIsCancelledAndNotRetried(t *testing.T) {
	s, _ := phaseServer(t, true)
	s.Policy.Allowed[ToolLLM] = true
	b := &fakeBroker{delay: time.Second}
	s.Broker = b
	s.Phases = PhaseLimits{Diagnosis: PhaseBound{Timeout: 20 * time.Millisecond}}
	req := Request{Tool: ToolLLM, Args: map[string]string{"prompt": "task"}}
	if _, r := s.Do(context.Background(), req); r.OK {
		t.Fatal("slow model exceeded phase bound")
	}
	if _, r := s.Do(context.Background(), req); r.OK || s.llmCalls != 1 {
		t.Fatal("stopped phase retried model")
	}
}
func TestPhaseEvidenceIsValueFreeAndSnapshotDoesNotReset(t *testing.T) {
	s, _ := phaseServer(t, true)
	s.Phases = PhaseLimits{Diagnosis: PhaseBound{MaxCalls: 3}, Repair: PhaseBound{MaxCalls: 2}}
	if u := s.PhaseUsage(); u.Observed || u.Current != "not_started" {
		t.Fatal(u)
	}
	if _, r := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "private-root-cause"}}); !r.OK {
		t.Fatal(r)
	}
	u := s.PhaseUsage()
	if !u.Observed || u.Current != "repair" || u.Diagnosis.Calls != 1 || !u.DiagnosisSubmitted || u.Repair.Calls != 0 {
		t.Fatal(u)
	}
	if s.PhaseUsage() != u {
		t.Fatal("snapshot changed phase allowance")
	}
}
func TestCancelledPhaseCannotSubmitOrMutate(t *testing.T) {
	s, f := phaseServer(t, false)
	s.Policy.Allowed[ToolSubmit] = true
	s.Phases = PhaseLimits{Repair: PhaseBound{MaxCalls: 3}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, r := s.Do(ctx, Request{Tool: ToolSubmit}); r.OK || s.Submitted() {
		t.Fatal("cancelled submission accepted")
	}
	if _, r := s.Do(ctx, Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}}); r.OK || f.setKey != "" {
		t.Fatal("cancelled mutation executed")
	}
}
