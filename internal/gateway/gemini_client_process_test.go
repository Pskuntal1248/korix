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
// packages, contacting providers, credentials or Docker. Local fake Gemini SSE
// chooses submit; actual MCP/supervisor reaches the Go gateway and shared ledger.
func TestPinnedGeminiMCPActualGateway(t *testing.T) { testGeminiGateway(t) }
func TestPinnedGeminiInjectedWaitArgumentRefused(t *testing.T) {
	t.Setenv("KORIX_TEST_GEMINI_WAIT", "1")
	testGeminiGateway(t)
}
func TestPinnedGeminiExplicitWaitMapping(t *testing.T) {
	t.Setenv("KORIX_TEST_GEMINI_WAIT", "mapped")
	testGeminiGateway(t)
}
func testGeminiGateway(t *testing.T) {
	binary := os.Getenv("KORIX_GEMINI_BINARY")
	if binary == "" {
		t.Skip("set KORIX_GEMINI_BINARY to reviewed Gemini CLI0.66.0")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("absolute reviewed client binary required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "client-probes/gemini_mcp_probe.py")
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
	if os.Getenv("KORIX_TEST_GEMINI_WAIT") == "1" {
		select {
		case <-server.SubmitCh():
			t.Fatal("client-injected undeclared argument accepted")
		default:
		}
		t.Log("Injected wait_for_previous is refused; production bridge must explicitly handle schema extension")
		return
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
