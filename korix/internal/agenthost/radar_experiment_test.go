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
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Docker-native Radar-style MCP fixture, not actual Radar or Kubernetes wire compatibility.
// Scripted fixture, scoped gateway/shared step budget and independent runner, fake app/reset.
type radarApp struct{ *simApp }

func (a *radarApp) ServiceStatus(context.Context) (string, error) {
	return `{"running":true,"status":"running"}`, nil
}

func (a *radarApp) HTTPGet(c context.Context, p string) (string, error) {
	if p != "/public-operation" {
		return "", errors.New("fixed public path required")
	}
	a.mu.Lock()
	healthy := a.env["APP_MODE"] == "ok"
	a.mu.Unlock()
	status := 503
	if healthy {
		status = 200
	}
	raw, e := json.Marshal(map[string]any{"status": status, "body": "public operation", "truncated": false})
	return string(raw), e
}
func TestRadarStyleMCPScopedDockerPortFreshRetry(t *testing.T)    { radarExperiment(t, "radar") }
func TestStratusWeakOracleMCPSharedBudgetFreshRetry(t *testing.T) { radarExperiment(t, "oracle") }
func TestScopedRollbackMCPSharedBudgetFreshRetry(t *testing.T)    { radarExperiment(t, "rollback") }
func (a *radarApp) AppMetrics(context.Context) (string, error) {
	return `{"cpu_percent":12,"memory_usage_bytes":2048,"processes_and_threads":3}`, nil
}
func radarExperiment(t *testing.T, kind string) {

	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	s, err := scenario.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	s.Limits.Agent.Duration = 5 * time.Second
	s.Agent.Tools = append(s.Agent.Tools, "app_status", "app_metrics", "http_get")
	root := t.TempDir()
	budget, err := experiment.OpenPersistedLedger("native-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 4, MaxTokens: 50000, MaxSteps: 100, MaxSeconds: 30}, time.Now(), filepath.Join(root, "budget.json"))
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
		pol, err := gateway.NewPolicy(append(append([]string{}, s.Agent.Tools...), "llm"), nil, gateway.Limits{})
		if err != nil {
			return runner.AttemptResources{}, err
		}
		srv := &gateway.Server{Policy: pol, Exec: &radarApp{app}, VisibleEnv: map[string]bool{"APP_MODE": true}, Ledger: shared}
		var process *localClientProc
		host := &agenthost.StreamHost{Server: srv, StopTimeout: time.Second, Spec: dockercli.AgentSpec{Name: "korix-agent-" + id, Image: "fake-image", RunID: id, Command: []string{"fake-client"}}}
		host.Start = func(c context.Context, _ ...string) (dockercli.Proc, error) {
			arguments := []string{"-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/radar_scoped_probe.py',run_name='__main__')"}

			if kind == "oracle" {
				arguments[len(arguments)-1] = "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/stratus_oracle_probe.py',run_name='__main__')"
			}
			if kind == "rollback" {
				arguments[len(arguments)-1] = "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/rollback_probe.py',run_name='__main__')"
			}
			cmd := exec.CommandContext(c, "python3", arguments...)
			cmd.Env = append(os.Environ(), "KORIX_TASK=Review scoped fixture evidence")
			if len(apps) > 1 {
				cmd.Env = append(cmd.Env, "KORIX_RADAR_FIXTURE_REPAIR=yes")
			}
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
			t.Cleanup(func() {
				if p.stderr.Len() > 0 {
					t.Log(p.stderr.String())
				}
			})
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
	report, err := runner.RunExperiment(ctx, s, "native-exp", 3, budget, factory, func(a runner.ExperimentAttempt) error {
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
