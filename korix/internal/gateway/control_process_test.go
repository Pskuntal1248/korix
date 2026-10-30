package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

type autosubmitEnv struct {
	*mcpEnv
	component, cause string
}

func (a *autosubmitEnv) SubmitDiagnosis(_ context.Context, component, cause string) error {
	a.component = component
	a.cause = cause
	return nil
}
func TestScriptedAndNegativeControlsUseActualGateway(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	for _, steps := range []int{10, 1, 2, 3, 4, 5, 6} {
		t.Run(strconv.Itoa(steps), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			dir := t.TempDir()
			names := []string{"get_env", "set_env", "submit"}
			if steps >= 5 && steps <= 6 {
				names = append(names, "submit_diagnosis")
			}
			tools, err := llmbroker.MCPTools(names)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(tools)
			catalog := filepath.Join(dir, "tools.json")
			os.WriteFile(catalog, raw, 0600)
			script := filepath.Join(dir, "script.json")
			actions := []map[string]any{{"tool": "get_env", "args": map[string]string{}}, {"tool": "set_env", "args": map[string]string{"key": "MODE", "value": "fixed"}}, {"tool": "submit", "args": map[string]string{}}}
			raw, _ = json.Marshal(actions)
			os.WriteFile(script, raw, 0600)
			arguments := []string{"-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-m", "korix_adapter.control", "--catalog", catalog}
			if steps == 2 {
				arguments = append(arguments, "--autosubmit-negative")
			} else {
				arguments = append(arguments, "--script", script)
			}

			if steps >= 3 && steps <= 6 {
				if os.Getenv("KORIX_AUTOSUBMIT_SOURCE") == "" {
					t.Skip("optional reviewed upstream autosubmit source required")
				}
				arguments = []string{"-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/autosubmit_scoped_probe.py',run_name='__main__')"}
			}
			cmd := exec.CommandContext(ctx, "python3", arguments...)
			cmd.Env = append(os.Environ(), "KORIX_TEST_AUTOSUBMIT_CATALOG="+catalog)
			cmd.Dir = filepath.Join("..", "..", "agents")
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
			policyNames := names
			if steps == 4 {
				policyNames = []string{"get_env"}
			}
			policy, err := gateway.NewPolicy(policyNames, nil, gateway.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			ledger, err := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 100, MaxSteps: func() int {
				if steps == 4 || steps == 6 {
					return 1
				}
				return steps
			}(), MaxSeconds: 30}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			app := &autosubmitEnv{mcpEnv: &mcpEnv{value: "broken"}}
			server := &gateway.Server{Policy: policy, Exec: app, VisibleEnv: map[string]bool{"MODE": true}, Ledger: ledger, RequireDiagnosisBeforeMutation: steps >= 5 && steps <= 6}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
			if err = cmd.Wait(); (err != nil) != (steps == 1 || steps == 4 || steps == 6) {
				t.Fatal("unexpected control exit", err, stderr.String())
			}
			if err = <-done; err != nil && !strings.Contains(err.Error(), "file already closed") {
				t.Fatal(err)
			}
			if steps >= 5 && steps <= 6 && (app.component != "unknown" || app.cause != "unknown") {
				t.Fatal("upstream placeholder treated as valid diagnosis", app.component, app.cause)
			}
			if steps == 1 || steps == 4 || steps == 6 {
				if app.value != "broken" || server.Submitted() {
					t.Fatal("budget bypass")
				}
			} else if steps == 2 || steps == 3 || steps == 5 {
				if app.value != "broken" || !server.Submitted() {
					t.Fatal("negative control repaired or missed submission")
				}
			} else if app.value != "fixed" || !server.Submitted() {
				t.Fatal("MCP repair did not complete")
			}
		})
	}
}

// Interactive trigger tests use real Python processes and the actual gateway.
// The test operator supplies triggers, never application output or the model.
func TestInteractiveNativeDemoUsesActualGateway(t *testing.T) {
	for _, mode := range []string{"repair", "skip", "quit", "budget"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			dir := t.TempDir()
			tools, err := llmbroker.MCPTools([]string{"get_env", "set_env", "submit"})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(tools)
			catalog := filepath.Join(dir, "tools.json")
			os.WriteFile(catalog, raw, 0600)
			triggers := filepath.Join(dir, "triggers")
			os.Mkdir(triggers, 0700)
			code := `import os,json
from pathlib import Path
from korix_adapter.control import controller
from korix_adapter.demo import run
path=Path(os.environ['KORIX_TEST_DEMO_TRIGGERS'])
mode=os.environ['KORIX_TEST_DEMO_MODE']
actions=[{'tool':'get_env','args':{}},{'tool':'set_env','args':{'key':'MODE','value':'fixed'}},{'tool':'submit','args':{}}]
def operator(i):
 action='quit' if mode=='quit' else ('skip' if mode=='skip' and i==1 else 'next')
 (path/action).touch(mode=0o600)
with controller(os.environ['KORIX_CONTROLLER_SOCKET']) as channel:
 result=run(channel,actions,path,on_wait=operator)
print(json.dumps(result))`
			cmd := exec.CommandContext(ctx, "python3", "-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-c", code)
			cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1", "KORIX_TEST_DEMO_TRIGGERS="+triggers, "KORIX_TEST_DEMO_MODE="+mode)
			cmd.Dir = filepath.Join("..", "..", "agents")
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
			policy, err := gateway.NewPolicy([]string{"get_env", "set_env", "submit"}, nil, gateway.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			steps := 10
			if mode == "budget" {
				steps = 1
			}
			budget, err := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 100, MaxSteps: steps, MaxSeconds: 30}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			defer budget.Close()
			app := &mcpEnv{value: "broken"}
			server := &gateway.Server{Policy: policy, Exec: app, VisibleEnv: map[string]bool{"MODE": true}, Ledger: budget}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
			if err = cmd.Wait(); (err != nil) != (mode == "budget") {
				t.Fatal(err, stderr.String())
			}
			if err = <-done; err != nil && !strings.Contains(err.Error(), "file already closed") {
				t.Fatal(err)
			}
			if mode == "repair" {
				if app.value != "fixed" || !server.Submitted() {
					t.Fatal("interactive repair missing")
				}
			} else if app.value != "broken" {
				t.Fatal("skip/quit/budget mutated app")
			}
			if mode == "skip" && !server.Submitted() {
				t.Fatal("skip incorrectly implied quit")
			}
			if (mode == "quit" || mode == "budget") && server.Submitted() {
				t.Fatal("submitted without operator/effect allowance")
			}
		})
	}
}
