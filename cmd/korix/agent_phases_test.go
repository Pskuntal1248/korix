package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProductionAgentFactoryMapsPhaseBoundsBeforeLaunch(t *testing.T) {
	s := &scenario.Scenario{Agent: &scenario.Agent{Runtime: "command", Entrypoint: "true", Tools: []string{"submit"}, Phases: &scenario.AgentPhases{Repair: scenario.AgentPhaseBounds{MaxCalls: -1}}}}
	dir := t.TempDir()
	budget, e := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 100, MaxSteps: 3, MaxSeconds: 10}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	defer budget.Close()
	agent, close, e := newAgentWithSharedLedger(s, &agentFake{}, "run-12345678", dir, "", "", budget)
	if e != nil {
		t.Fatal(e)
	}
	defer close.Close()
	// Invalid inner limits must stop before process launch. No fake launcher or
	// Docker daemon is needed, which also tests the production field mapping.
	if e = agent.Run(context.Background()); e == nil {
		t.Fatal("invalid phase bounds reached launcher")
	}
	raw, e := os.ReadFile(filepath.Join(dir, "agent-phase-usage.json"))
	if e != nil {
		t.Fatal(e)
	}
	var usage gateway.PhaseUsage
	if json.Unmarshal(raw, &usage) != nil || usage.Observed || usage.Current != "not_started" {
		t.Fatal("phase failure evidence missing", string(raw))
	}
}
