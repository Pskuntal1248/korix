package gateway

import (
	"context"
	"errors"
	"time"
)

// PhaseBound is an optional inner ceiling. It never expands the run/experiment
// budget. No automatic diagnosis is submitted when a phase is exhausted.
type PhaseBound struct {
	MaxCalls    int
	MaxLLMCalls int
	Timeout     time.Duration
}
type PhaseLimits struct {
	Diagnosis PhaseBound
	Repair    PhaseBound
}

func (p PhaseLimits) enabled() bool { return p != (PhaseLimits{}) }
func (p PhaseLimits) Validate() error {
	for _, bound := range []PhaseBound{p.Diagnosis, p.Repair} {
		if bound.MaxCalls < 0 || bound.MaxCalls > 1000 || bound.MaxLLMCalls < 0 || bound.MaxLLMCalls > 200 || bound.Timeout < 0 || bound.Timeout > time.Hour {
			return errors.New("invalid phase inner bounds")
		}
	}
	return nil
}

// BeginPhases starts clocks at actual agent execution, not backend setup. The
// host must call it before launching the process. Repeated starts refuse and
// cannot reset consumed allowances. Lazy start protects direct gateway callers.
func (s *Server) BeginPhases() error { s.mu.Lock(); defer s.mu.Unlock(); return s.beginPhasesLocked() }
func (s *Server) beginPhasesLocked() error {
	if s.phaseStarted {
		return errors.New("agent phases already started")
	}
	if err := s.Phases.Validate(); err != nil {
		return err
	}
	if s.Phases.enabled() && !s.RequireDiagnosisBeforeMutation && (s.Phases.Diagnosis != PhaseBound{}) {
		return errors.New("diagnosis phase bounds require a diagnosis workflow")
	}
	s.phaseStarted = true
	s.phaseStartedAt = s.phaseNow()
	return nil
}
func (s *Server) phaseNow() time.Time {
	if s.phaseClock != nil {
		return s.phaseClock()
	}
	return time.Now()
}
func (s *Server) phaseContext(ctx context.Context, tool string) (context.Context, context.CancelFunc, error) {
	noop := func() {}
	if !s.Phases.enabled() {
		return ctx, noop, nil
	}
	if !s.phaseStarted {
		if err := s.beginPhasesLocked(); err != nil {
			return ctx, noop, err
		}
	}
	if s.phaseStopped {
		return ctx, noop, errors.New("agent phase allowance exhausted; stop attempt")
	}
	phase := 1
	bound := s.Phases.Repair
	if s.RequireDiagnosisBeforeMutation && !s.diagnosisSubmitted {
		phase = 0
		bound = s.Phases.Diagnosis
	}
	s.phaseCalls[phase]++
	if tool == ToolLLM {
		s.phaseLLMCalls[phase]++
	}
	if bound.MaxCalls > 0 && s.phaseCalls[phase] > bound.MaxCalls || bound.MaxLLMCalls > 0 && s.phaseLLMCalls[phase] > bound.MaxLLMCalls {
		s.phaseStopped = true
		return ctx, noop, errors.New("agent phase allowance exhausted; stop attempt")
	}
	if bound.Timeout > 0 {
		deadline := s.phaseStartedAt.Add(bound.Timeout)
		if !s.phaseNow().Before(deadline) {
			s.phaseStopped = true
			return ctx, noop, errors.New("agent phase deadline reached; stop attempt")
		}
		limited, cancel := context.WithDeadline(ctx, deadline)
		return limited, cancel, nil
	}
	return ctx, noop, nil
}

// PhaseUsage contains no prompts, diagnosis labels, app data or credentials.
// Observed means explicit inner accounting was enabled, not successful grading.
type PhaseUsage struct {
	Observed           bool          `json:"observed"`
	Current            string        `json:"current"`
	Stopped            bool          `json:"stopped"`
	DiagnosisSubmitted bool          `json:"diagnosis_submitted"`
	Diagnosis          PhaseCounters `json:"diagnosis"`
	Repair             PhaseCounters `json:"repair"`
}
type PhaseCounters struct {
	Calls          int     `json:"calls"`
	ModelCalls     int     `json:"model_calls"`
	MaxCalls       int     `json:"max_calls"`
	MaxModelCalls  int     `json:"max_model_calls"`
	TimeoutSeconds float64 `json:"timeout_seconds"`
}

func (s *Server) PhaseUsage() PhaseUsage {
	s.mu.Lock()
	defer s.mu.Unlock()
	usage := PhaseUsage{Observed: s.phaseStarted && s.Phases.enabled(), Current: "repair", Stopped: s.phaseStopped, DiagnosisSubmitted: s.diagnosisSubmitted}
	if s.RequireDiagnosisBeforeMutation && !s.diagnosisSubmitted {
		usage.Current = "diagnosis"
	}
	if !s.phaseStarted {
		usage.Current = "not_started"
	} else if s.submitted {
		usage.Current = "submitted"
	}
	counter := func(index int, b PhaseBound) PhaseCounters {
		return PhaseCounters{s.phaseCalls[index], s.phaseLLMCalls[index], b.MaxCalls, b.MaxLLMCalls, b.Timeout.Seconds()}
	}
	usage.Diagnosis = counter(0, s.Phases.Diagnosis)
	usage.Repair = counter(1, s.Phases.Repair)
	return usage
}

// PhaseStopped is authoritative even if a late submit closed the submit
// channel. A timed-out effect must never become success through that race.
func (s *Server) PhaseStopped() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.phaseStopped }
