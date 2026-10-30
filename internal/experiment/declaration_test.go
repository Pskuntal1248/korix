package experiment

import (
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"testing"
)

func TestResetDigestBindsHiddenDiagnosisAndAgentModel(t *testing.T) {
	s, err := scenario.Load("../../test/agent-e2e/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s.Agent.Tools = append(s.Agent.Tools, "submit_diagnosis")
	s.Diagnosis = &diagnosis.Expected{Component: "app", Cause: "config-invalid"}
	digest, err := ScenarioDigest(s)
	if err != nil {
		t.Fatal(err)
	}
	contract, _ := resetFixture(t)
	contract.ScenarioSHA256 = digest
	if err = contract.VerifyScenario(s); err != nil {
		t.Fatal(err)
	}
	s.Diagnosis.Cause = "process-crash"
	if contract.VerifyScenario(s) == nil {
		t.Fatal("hidden grading declaration change accepted")
	}
	s.Diagnosis.Cause = "config-invalid"
	s.Agent.Task = "different owner task"
	if contract.VerifyScenario(s) == nil {
		t.Fatal("agent task change accepted")
	}
	if _, err = ScenarioDigest(nil); err == nil {
		t.Fatal("nil scenario")
	}
}
