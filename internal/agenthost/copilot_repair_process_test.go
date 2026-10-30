package agenthost_test

import (
	"bytes"
	"context"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type copilotProbeAgent struct {
	server *gateway.Server
	log    bytes.Buffer
}

func (a *copilotProbeAgent) Run(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "python3", "client-probes/copilot_mcp_probe.py")
	cmd.Dir = filepath.Join("..", "..", "agents")
	cmd.Env = append(os.Environ(), "KORIX_TEST_REAL_CONTROLLER=1", "KORIX_TEST_COPILOT_REPAIR=1")
	cmd.Stderr = &a.log
	in, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { defer in.Close(); done <- a.server.ServeStream(ctx, out, in) }()
	err := cmd.Wait()
	streamErr := <-done
	if err != nil {
		return err
	}
	return streamErr
}

// Actual pinned Copilot executes MCP mutation/submission; the real runner verifies
// baseline, manifested fault and repair via independent local HTTP. App/backend
// and provider are test substitutes, not Docker, autonomous diagnosis or billing.
func TestPinnedCopilotRepairsSimulatedAppWithIndependentRunner(t *testing.T) {
	if os.Getenv("KORIX_COPILOT_BINARY") == "" {
		t.Skip("optional reviewed copilot-cli 1.0.105 required")
	}
	s, e := scenario.Parse(strings.NewReader(yml))
	if e != nil {
		t.Fatal(e)
	}
	s.Limits.Agent.Duration = 15 * time.Second
	app := newSim()
	defer app.srv.Close()
	pol, e := gateway.NewPolicy([]string{"set_env", "submit"}, nil, gateway.Limits{})
	if e != nil {
		t.Fatal(e)
	}
	budget, e := experiment.OpenLedger(experiment.Budget{MaxUSD: 1, MaxCalls: 2, MaxTokens: 1000, MaxSteps: 10, MaxSeconds: 30}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	defer budget.Close()
	server := &gateway.Server{Policy: pol, Exec: app, Ledger: budget}
	agent := &copilotProbeAgent{server: server}
	evidence, e := ledger.Open(filepath.Join(t.TempDir(), "evidence.jsonl"), "copilot-repair-test")
	if e != nil {
		t.Fatal(e)
	}
	defer evidence.Close()
	result, e := runner.Run(context.Background(), s, app, agent, evidence)
	if e != nil || !result.Passed || !result.Scored || result.Baseline == nil || !result.Baseline.Passed || result.FaultManifested == nil || !*result.FaultManifested || !app.torn {
		t.Fatal(result, e, agent.log.String())
	}
	if budget.Remaining().MaxSteps != 8 || budget.Remaining().MaxCalls != 2 {
		t.Fatal("mutation and submit must charge exactly two steps, no real model", budget.Remaining())
	}
	t.Log(agent.log.String())
}
