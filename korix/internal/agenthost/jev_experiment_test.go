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

// Actual pinned Jev pure core and MCP companion, real broker/shared allowance/runner.
// Scripted primary fixture and fake provider/app/reset, no TypeSafe or agent-quality evidence.
type jevApp struct{ *simApp }

func (a *jevApp) ServiceStatus(context.Context) (string, error) {
	return `{"running":true,"status":"running"}`, nil
}

func TestPinnedJevMCPControllerExperimentFreshRetry(t *testing.T) {

	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	s, err := scenario.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	s.Limits.Agent.Duration = 5 * time.Second
	s.Agent.Tools = append(s.Agent.Tools, "app_status")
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
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		var request struct {
			Messages []llmbroker.Message `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
			t.Error(e)
			return
		}
		if len(request.Messages) != 1 {
			t.Error("complete Jev request missing")
			return
		}
		var prompt struct {
			Port      string `json:"port"`
			Questions map[string]struct {
				Type     string          `json:"type"`
				Criteria json.RawMessage `json:"criteria"`
			} `json:"questions"`
		}
		if e := json.Unmarshal([]byte(request.Messages[0].Content), &prompt); e != nil || prompt.Port != "jev-scoped-controller-evaluator" {
			t.Error("Jev prompt lost")
			return
		}
		answers := map[string]any{}
		for name, q := range prompt.Questions {
			switch q.Type {
			case "noul":
				answers[name] = map[string]any{"type": "noul", "noul": .9}
			case "score":
				answers[name] = map[string]any{"type": "score", "score": 3, "confidence": .8}
			case "choice":
				var criteria map[string]any
				json.Unmarshal(q.Criteria, &criteria)
				probs := map[string]float64{}
				for k := range criteria {
					probs[k] = 0
				}
				probs["test_1"] = 1
				answers[name] = map[string]any{"type": "choice", "choice": "test_1", "confidence": .8, "probabilities": probs}
			default:
				t.Error("unexpected typed question")
			}
		}
		content, _ := json.Marshal(map[string]any{"answers": answers})
		payload := map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: string(content)}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}}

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
		broker, e := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "FAKE_TEST_KEY", Endpoint: provider.URL, Model: "fake-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 2000, ToolNames: s.Agent.Tools})
		if e != nil {
			return runner.AttemptResources{}, e
		}
		broker.SetExperimentLedger(shared, id)
		srv := &gateway.Server{Broker: broker, Policy: pol, Exec: &jevApp{app}, VisibleEnv: map[string]bool{"APP_MODE": true}, Ledger: shared}
		var process *localClientProc
		host := &agenthost.StreamHost{Server: srv, StopTimeout: time.Second, Spec: dockercli.AgentSpec{Name: "korix-agent-" + id, Image: "fake-image", RunID: id, Command: []string{"fake-client"}}}
		host.Start = func(c context.Context, _ ...string) (dockercli.Proc, error) {
			arguments := []string{"-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/jev_scoped_probe.py',run_name='__main__')"}

			cmd := exec.CommandContext(c, "python3", arguments...)
			cmd.Env = append(os.Environ(), "KORIX_TASK=Review scoped fixture evidence")
			if len(apps) > 1 {
				cmd.Env = append(cmd.Env, "KORIX_JEV_FIXTURE_REPAIR=yes")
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
	if providerCalls.Load() != 4 || budget.Remaining().MaxCalls != 0 {
		t.Fatal("native model budget mismatch", providerCalls.Load(), budget.Remaining())
	}
	if budget.Remaining().MaxSteps >= 95 {
		t.Fatal("shared tools/phases not charged")
	}
}

func TestPinnedJevMCPUnknownBillingStopsBeforeRetry(t *testing.T) {

	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	s, err := scenario.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	s.Limits.Agent.Duration = 5 * time.Second
	s.Agent.Tools = append(s.Agent.Tools, "app_status")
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
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		var request struct {
			Messages []llmbroker.Message `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
			t.Error(e)
			return
		}
		if len(request.Messages) != 1 {
			t.Error("complete Jev request missing")
			return
		}
		var prompt struct {
			Port      string `json:"port"`
			Questions map[string]struct {
				Type     string          `json:"type"`
				Criteria json.RawMessage `json:"criteria"`
			} `json:"questions"`
		}
		if e := json.Unmarshal([]byte(request.Messages[0].Content), &prompt); e != nil || prompt.Port != "jev-scoped-controller-evaluator" {
			t.Error("Jev prompt lost")
			return
		}
		answers := map[string]any{}
		for name, q := range prompt.Questions {
			switch q.Type {
			case "noul":
				answers[name] = map[string]any{"type": "noul", "noul": .9}
			case "score":
				answers[name] = map[string]any{"type": "score", "score": 3, "confidence": .8}
			case "choice":
				var criteria map[string]any
				json.Unmarshal(q.Criteria, &criteria)
				probs := map[string]float64{}
				for k := range criteria {
					probs[k] = 0
				}
				probs["test_1"] = 1
				answers[name] = map[string]any{"type": "choice", "choice": "test_1", "confidence": .8, "probabilities": probs}
			default:
				t.Error("unexpected typed question")
			}
		}
		content, _ := json.Marshal(map[string]any{"answers": answers})
		payload := map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": llmbroker.Message{Role: "assistant", Content: string(content)}}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5}}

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
		broker, e := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "FAKE_TEST_KEY", Endpoint: provider.URL, Model: "fake-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 2000, ToolNames: s.Agent.Tools})
		if e != nil {
			return runner.AttemptResources{}, e
		}
		broker.SetExperimentLedger(shared, id)
		srv := &gateway.Server{Broker: broker, Policy: pol, Exec: &jevApp{app}, VisibleEnv: map[string]bool{"APP_MODE": true}, Ledger: shared}
		var process *localClientProc
		host := &agenthost.StreamHost{Server: srv, StopTimeout: time.Second, Spec: dockercli.AgentSpec{Name: "korix-agent-" + id, Image: "fake-image", RunID: id, Command: []string{"fake-client"}}}
		host.Start = func(c context.Context, _ ...string) (dockercli.Proc, error) {
			arguments := []string{"-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", "-c", "import runpy,sys;sys.path.insert(0,'.');runpy.run_path('client-probes/jev_scoped_probe.py',run_name='__main__')"}

			cmd := exec.CommandContext(c, "python3", arguments...)
			cmd.Env = append(os.Environ(), "KORIX_TASK=Review scoped fixture evidence")
			if len(apps) > 1 {
				cmd.Env = append(cmd.Env, "KORIX_JEV_FIXTURE_REPAIR=yes")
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
	if err == nil || report.Passed || len(report.Attempts) != 1 || providerCalls.Load() != 1 {
		t.Fatal(report, err, providerCalls.Load())
	}

}
