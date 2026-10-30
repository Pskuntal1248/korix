package gateway_test

import (
	"bytes"
	"context"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Explicit optional test uses the actual pinned client binary, without installing
// packages, contacting providers, credentials or Docker. Local fake Chat Completions
// chooses submit; actual MCP/supervisor reaches the Go gateway and shared ledger.
func TestPinnedOpenCodeMCPActualGateway(t *testing.T) {
	for _, mode := range []string{"default-title", "fixed-title"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "fixed-title" {
				t.Setenv("KORIX_OPENCODE_FIXED_TITLE", "1")
			}
			testOpenCodeGateway(t)
		})
	}
}
func testOpenCodeGateway(t *testing.T) {
	binary := os.Getenv("KORIX_OPENCODE_BINARY")
	if binary == "" {
		t.Skip("set KORIX_OPENCODE_BINARY to reviewed OpenCode 1.19.5")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("absolute reviewed client binary required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "client-probes/opencode_mcp_probe.py")
	cmd.Dir = filepath.Join("..", "..", "agents")
	cmd.Env = append(os.Environ(), "KORIX_TEST_REAL_CONTROLLER=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	policy, err := gateway.NewPolicy([]string{"submit"}, nil, gateway.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	budget, err := experiment.OpenLedger(experiment.Budget{MaxUSD: 1, MaxCalls: 1, MaxTokens: 100, MaxSteps: 5, MaxSeconds: 30}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	server := &gateway.Server{Policy: policy, Ledger: budget}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
	if err = cmd.Wait(); err != nil {
		t.Fatal(err, stderr.String())
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case <-server.SubmitCh():
	default:
		t.Fatal("real client did not submit through actual gateway", stderr.String())
	}
	if budget.Remaining().MaxSteps != 4 || budget.Remaining().MaxCalls != 1 {
		t.Fatal("tool was not charged exactly once or unexpected model reservation", budget.Remaining())
	}
	t.Log(stderr.String())
}
