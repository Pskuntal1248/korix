package scenario

import (
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"testing"
	"time"
)

func TestAgentPhaseBoundsRequireWorkflowAndFiniteInnerLimits(t *testing.T) {
	s := parse(t, base)
	s.Agent.Phases = &AgentPhases{Diagnosis: AgentPhaseBounds{MaxCalls: 1}}
	if s.Validate() == nil {
		t.Fatal("diagnosis phase without workflow accepted")
	}
	s.Diagnosis = &diagnosis.Expected{Component: "app", Cause: "process-crash"}
	s.Agent.Tools = append(s.Agent.Tools, "submit_diagnosis")
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, bound := range []AgentPhaseBounds{{MaxCalls: -1}, {MaxLLMCalls: 201}, {Timeout: Duration{Duration: 2 * time.Hour}}} {
		s.Agent.Phases.Repair = bound
		if s.Validate() == nil {
			t.Fatal("invalid phase bounds accepted")
		}
	}
}
