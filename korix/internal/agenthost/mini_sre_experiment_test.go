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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Real exact upstream loop with explicit scoped-command port, broker and runner.
// Fake provider/app/reset verifier, no upstream shell/conductor/Docker parity.
func TestPinnedMiniSREScopedExperimentFreshRetry(t *testing.T)  { miniExperiment(t, false, false) }
func TestPinnedMiniSREScopedHTTPServiceExperiment(t *testing.T) { miniExperiment(t, true, false) }
func TestPinnedMiniSREServiceScopeRefusalStops(t *testing.T)    { miniExperiment(t, true, true) }
func miniExperiment(t *testing.T, service bool, denied bool) {
	if os.Getenv("KORIX_MINI_SRE_SOURCE") == "" {
		t.Skip("optional exact reviewed upstream source required")
	}

	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	s, err := scenario.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	s.Limits.Agent.Duration = 5 * time.Second
	if service {
		s.App.Build = nil
		s.App.Compose = &scenario.Compose{File: "compose.yaml", Service: "api", Port: 8080}
		s.Agent.Tools = []string{"http_get", "service_status", "set_service_env", "submit"}
		s.Agent.AllowedServices = []string{"db"}
		s.Agent.ServiceEnvKeys = map[string][]string{"db": {"APP_MODE"}}
	}
	root := t.TempDir()
	catalog := filepath.Join(root, "tools.json")
	tools, err := llmbroker.MCPTools(s.Agent.Tools)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(tools)
	if err = os.WriteFile(catalog, raw, 0600); err != nil {
		t.Fatal(err)
	}
	budget, err := experiment.OpenPersistedLedger("native-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 5, MaxTokens: 10000, MaxSteps: 100, MaxSeconds: 30}, time.Now(), filepath.Join(root, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	var apps []*simApp
	var feedbacks []experiment.Feedback
	records := 0
	verifications := 0
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		number := providerCalls.Add(1)
		tool := "submit"
		args := "{}"
		if number == 2 {
			tool = "set_env"
			args = `{"key":"APP_MODE","value":"ok"}`
		}
		if service {
			switch number {
			case 1:
				tool, args = "http_get", `{"path":"/"}`
			case 2:
				tool, args = "submit", "{}"
			case 3:
				tool, args = "service_status", `{"service":"db"}`
				if denied {
					args = `{"service":"outside"}`
				}
			case 4:
				tool, args = "set_service_env", `{"service":"db","key":"APP_MODE","value":"ok"}`
			default:
				tool, args = "submit", "{}"
			}
		}

		raw, _ := io.ReadAll(r.Body)
		if !service && number == 2 && strings.Contains(string(raw), "returncode") {
			t.Error("previous upstream session carried into fresh attempt")
		}
		if !service && number == 3 && !strings.Contains(string(raw), "returncode") {
			t.Error("current complete session observation missing")
		}
		payload := map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: "```bash\nkorix-tool " + tool + " " + args + "\n```"}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}}

		json.NewEncoder(w).Encode(payload)
	}))
	defer provider.Close()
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
		broker, e := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "FAKE_TEST_KEY", Endpoint: provider.URL, Model: "fake-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 100, ToolNames: s.Agent.Tools})
		if e != nil {
			return runner.AttemptResources{}, e
		}
		broker.SetExperimentLedger(shared, id)
		srv := &gateway.Server{Broker: broker, Policy: pol, Exec: &miniServiceApp{app}, AllowedServices: map[string]bool{"db": true}, ServiceEnvKeys: map[string]map[string]bool{"db": {"APP_MODE": true}}, VisibleEnv: map[string]bool{"APP_MODE": true}, Ledger: shared}
		var process *localClientProc
		host := &agenthost.StreamHost{Server: srv, StopTimeout: time.Second, Spec: dockercli.AgentSpec{Name: "korix-agent-" + id, Image: "fake-image", RunID: id, Command: []string{"fake-client"}}}
		host.Start = func(c context.Context, _ ...string) (dockercli.Proc, error) {
			arguments := []string{"-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/mini_sre_scoped_probe.py',run_name='__main__')"}

			arguments = append(arguments, "--catalog", catalog)
			if service {
				arguments = append(arguments, "--observe", "--service", "db")
			}
			cmd := exec.CommandContext(c, "python3", arguments...)
			cmd.Env = append(os.Environ(), "KORIX_TASK=Repair with scoped tools then submit.", "KORIX_PRODUCT_PROFILE=sregym-mini-sre", "KORIX_AGENT_MAX_STEPS=80", "KORIX_AGENT_SECONDS=5")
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
	report, err := runner.RunExperiment(ctx, s, "native-exp", 3, budget, factory, func(a runner.ExperimentAttempt) error {
		records++
		raw, e := json.Marshal(a)
		if e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(root, a.ID+".json"), raw, 0600)
	})
	if denied {
		if err == nil || report.Passed || len(apps) != 2 || providerCalls.Load() != 3 {
			t.Fatal("scope refusal retried", report, err, providerCalls.Load())
		}
		return
	}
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
	wantCalls := int32(3)
	wantRemaining := 2
	if service {
		wantCalls = 5
		wantRemaining = 0
	}
	if providerCalls.Load() != wantCalls || budget.Remaining().MaxCalls != wantRemaining {
		t.Fatal("native model budget mismatch", providerCalls.Load(), budget.Remaining())
	}
	if budget.Remaining().MaxSteps >= 95 {
		t.Fatal("shared tools/phases not charged")
	}
}

type miniServiceApp struct{ *simApp }

func (a *miniServiceApp) HTTPGet(ctx context.Context, path string) (string, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", a.srv.URL+path, nil)
	if e != nil {
		return "", e
	}
	r, e := http.DefaultClient.Do(req)
	if e != nil {
		return "", e
	}
	defer r.Body.Close()
	v, _ := json.Marshal(map[string]any{"status": r.StatusCode, "body": "app", "truncated": false})
	return string(v), nil
}
func (a *miniServiceApp) ServiceStatus(context.Context, string) (string, error) {
	return `{"running":true,"status":"running"}`, nil
}
func (a *miniServiceApp) SetServiceEnv(ctx context.Context, service, key, value string) (string, error) {
	if service != "db" {
		return "", errors.New("wrong service")
	}
	return a.SetEnv(ctx, key, value)
}

func (a *miniServiceApp) RestartService(context.Context, string) (string, error) {
	return "", errors.New("not declared")
}
