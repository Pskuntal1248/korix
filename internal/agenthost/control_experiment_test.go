package agenthost_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Real control processes and actual runner; fake HTTP app and reset verifier.
// Passing scripted repair is a control result, never autonomous agent success.
func TestScriptedControlExperimentIsIndependentlyGraded(t *testing.T) { controlExperiment(t, false) }
func TestInteractiveDemoExperimentIsIndependentlyGraded(t *testing.T) { controlExperiment(t, true) }
func controlExperiment(t *testing.T, interactive bool) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	s, err := scenario.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	s.Limits.Agent.Duration = 3 * time.Second
	root := t.TempDir()
	script := filepath.Join(root, "script.json")
	actions := []map[string]any{{"tool": "get_env", "args": map[string]string{}}, {"tool": "set_env", "args": map[string]string{"key": "APP_MODE", "value": "ok"}}, {"tool": "submit", "args": map[string]string{}}}
	scriptRaw, _ := json.Marshal(actions)
	if err := os.WriteFile(script, scriptRaw, 0600); err != nil {
		t.Fatal(err)
	}

	catalog := filepath.Join(root, "tools.json")
	tools, err := llmbroker.MCPTools(s.Agent.Tools)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(tools)
	if err = os.WriteFile(catalog, raw, 0600); err != nil {
		t.Fatal(err)
	}
	budget, err := experiment.OpenPersistedLedger("control-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 100, MaxSteps: 100, MaxSeconds: 30}, time.Now(), filepath.Join(root, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	var apps []*simApp
	var feedbacks []experiment.Feedback
	records := 0
	verifications := 0
	factory := func(ctx context.Context, id string, feedback experiment.Feedback, shared *experiment.Ledger) (runner.AttemptResources, error) {
		if shared != budget {
			t.Fatal("changed aggregate budget")
		}
		app := newSim()
		apps = append(apps, app)
		feedbacks = append(feedbacks, feedback)
		pol, err := gateway.NewPolicy(s.Agent.Tools, nil, gateway.Limits{})
		if err != nil {
			return runner.AttemptResources{}, err
		}
		srv := &gateway.Server{Policy: pol, Exec: app, VisibleEnv: map[string]bool{"APP_MODE": true}, Ledger: shared}
		var process *localClientProc
		host := &agenthost.StreamHost{Server: srv, StopTimeout: time.Second, Spec: dockercli.AgentSpec{Name: "korix-agent-" + id, Image: "fake-image", RunID: id, Command: []string{"fake-client"}}}
		host.Start = func(c context.Context, _ ...string) (dockercli.Proc, error) {
			arguments := []string{"-m", "korix_adapter.supervisor", "--timeout", "5", "--", "python3", "-m", "korix_adapter.control", "--catalog", catalog}
			if len(apps) == 1 {
				arguments = append(arguments, "--autosubmit-negative")
			} else {
				arguments = append(arguments, "--script", script)
			}
			if len(apps) == 1 && os.Getenv("KORIX_AUTOSUBMIT_SOURCE") != "" {
				arguments = []string{"-m", "korix_adapter.supervisor", "--timeout", "5", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/autosubmit_scoped_probe.py',run_name='__main__')"}
			}

			if interactive && len(apps) > 1 {
				triggers := filepath.Join(root, id+"-triggers")
				if err := os.Mkdir(triggers, 0700); err != nil {
					return nil, err
				}
				// Test operator explicitly advances each action. Production waits for a
				// human/operator trigger and never advances on model/application output.
				code := `import sys,json
from pathlib import Path
from korix_adapter.control import controller,load_bounded
from korix_adapter.demo import run
catalog,script,triggers=sys.argv[1:]
with controller(__import__('os').environ['KORIX_CONTROLLER_SOCKET']) as channel:
 result=run(channel,load_bounded(script),triggers,on_wait=lambda i:(Path(triggers)/'next').touch(mode=0o600))
print(json.dumps(result))`
				arguments = []string{"-m", "korix_adapter.supervisor", "--timeout", "5", "--", "python3", "-c", code, catalog, script, triggers}
			}
			cmd := exec.CommandContext(c, "python3", arguments...)
			cmd.Env = append(os.Environ(), "KORIX_TEST_AUTOSUBMIT_CATALOG="+catalog)
			cmd.Dir = filepath.Join("..", "..", "agents")
			p := &localClientProc{cmd: cmd}
			cmd.Stderr = &p.stderr
			p.in, err = cmd.StdinPipe()
			if err != nil {
				return nil, err
			}
			p.out, err = cmd.StdoutPipe()
			if err != nil {
				return nil, err
			}
			if err = cmd.Start(); err != nil {
				return nil, err
			}
			process = p
			return p, nil
		}
		host.Exec = func(context.Context, ...string) (string, error) {
			if process != nil {
				process.Kill()
			}
			return "", nil
		}
		evidence, err := ledger.Open(filepath.Join(root, id+".jsonl"), id)
		if err != nil {
			return runner.AttemptResources{}, err
		}
		return runner.AttemptResources{FreshIdentity: id, Backend: app, Agent: host, Evidence: evidence, Close: evidence, VerifyReset: func(c context.Context, b runner.Backend) error {
			verifications++
			if b != app {
				return errors.New("wrong backend")
			}
			app.mu.Lock()
			defer app.mu.Unlock()
			if app.env["APP_MODE"] != "ok" {
				return errors.New("not fresh fake baseline")
			}
			return c.Err()
		}}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	report, err := runner.RunExperiment(ctx, s, "control-exp", 3, budget, factory, func(a runner.ExperimentAttempt) error {
		records++
		raw, e := json.Marshal(a)
		if e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(root, a.ID+".json"), raw, 0600)
	})
	if err != nil || !report.Passed || len(report.Attempts) != 2 || records != 2 || verifications != 2 {
		t.Fatal(report, err, records, verifications)
	}
	if feedbacks[0] != experiment.FeedbackNone || feedbacks[1] != experiment.FeedbackRepairFailed || apps[0] == apps[1] {
		t.Fatal("fresh attempt/feedback contract")
	}
	for _, app := range apps {
		if !app.torn {
			t.Fatal("app teardown skipped")
		}
	}
	if report.Attempts[0].Result.Passed || !report.Attempts[1].Result.Passed {
		t.Fatal("independent grade ignored")
	}
	if budget.Remaining().MaxSteps >= 95 {
		t.Fatal("shared tools/phases not charged")
	}
}
