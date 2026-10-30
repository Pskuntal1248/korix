package agenthost_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func TestPinnedStratusValidateRollbackUsesSharedBrokerAndGrade(t *testing.T) {
	for _, mode := range []string{"pass", "summary-refused", "http-unknown", "rollback-refused", "exhausted"} {
		t.Run(mode, func(t *testing.T) { stratusValidate(t, mode, false) })
	}
}
func TestActualPinnedStratusDriverUsesSharedBrokerAndGrade(t *testing.T) {
	for _, mode := range []string{"pass", "summary-refused", "http-unknown", "rollback-refused", "exhausted"} {
		t.Run(mode, func(t *testing.T) { stratusValidate(t, mode, true) })
	}
}
func stratusValidate(t *testing.T, mode string, actual bool) {
	if os.Getenv("KORIX_STRATUS_PYTHON") == "" || os.Getenv("KORIX_STRATUS_SOURCE") == "" {
		t.Skip("optional pinned graph source and reviewed Python dependency environment required")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	s, err := scenario.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	s.Limits.Agent.Duration = 10 * time.Second
	s.Agent.Tools = []string{"get_env", "set_env", "app_status", "http_get", "submit_diagnosis", "submit"}
	root := t.TempDir()
	contract := filepath.Join(root, "http.json")
	if err := os.WriteFile(contract, []byte(`{"path":"/","status":200}`), 0600); err != nil {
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
	budget, err := experiment.OpenPersistedLedger("native-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 7, MaxTokens: 100000, MaxSteps: 100, MaxSeconds: 30}, time.Now(), filepath.Join(root, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	var apps []*validateSim
	var servers []*gateway.Server
	var feedbacks []experiment.Feedback
	records := 0
	verifications := 0
	var providerCalls atomic.Int32
	var hostUsed *agenthost.StreamHost
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		number := providerCalls.Add(1)
		if mode == "summary-refused" && number == 2 {
			w.WriteHeader(500)
			return
		}
		tool := "submit"
		args := "{}"
		switch number {
		case 1:
			tool = "submit_diagnosis"
			args = `{"component":"app","cause":"candidate"}`
		case 3:
			tool = "set_env"
			args = `{"key":"APP_MODE","value":"wrong"}`
		case 6:
			tool = "set_env"
			args = `{"key":"APP_MODE","value":"ok"}`
		}
		message := map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": fmt.Sprint(number), "type": "function", "function": map[string]any{"name": tool, "arguments": args}}}}
		if number == 2 || number == 5 {
			message = map[string]any{"role": "assistant", "content": "Complete summary, no hidden evaluation truth."}
		}
		finish := "tool_calls"
		if number == 2 || number == 5 {
			finish = "stop"
		}
		payload := map[string]any{"choices": []any{map[string]any{"finish_reason": finish, "message": message}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}}

		json.NewEncoder(w).Encode(payload)
	}))
	defer provider.Close()
	factory := func(ctx context.Context, id string, feedback experiment.Feedback, shared *experiment.Ledger) (runner.AttemptResources, error) {
		if shared != budget {
			t.Fatal("changed aggregate budget")
		}
		app := &validateSim{diagnosisSim: &diagnosisSim{simApp: newSim()}, mode: mode}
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
		srv := &gateway.Server{Broker: broker, Policy: pol, Trace: func(e gateway.TraceEvent) error {
			if e.Response != nil && !e.Response.OK {
				t.Logf("refused %+v", *e.Response)
			}
			return nil
		}, Exec: app, VisibleEnv: map[string]bool{"APP_MODE": true}, Ledger: shared, RequireDiagnosisBeforeMutation: true, Phases: gateway.PhaseLimits{Diagnosis: gateway.PhaseBound{MaxCalls: 20, MaxLLMCalls: 2, Timeout: 8 * time.Second}, Repair: gateway.PhaseBound{MaxCalls: 80, MaxLLMCalls: 6, Timeout: 8 * time.Second}}}
		servers = append(servers, srv)
		var process *localClientProc
		host := &agenthost.StreamHost{Server: srv, StopTimeout: time.Second, Spec: dockercli.AgentSpec{Name: "korix-agent-" + id, Image: "fake-image", RunID: id, Command: []string{"fake-client"}}}
		hostUsed = host
		host.Start = func(c context.Context, _ ...string) (dockercli.Proc, error) {
			python := os.Getenv("KORIX_STRATUS_PYTHON")
			attempts := "2"
			if mode == "exhausted" {
				attempts = "1"
			}
			arguments := []string{"-m", "korix_adapter.supervisor", "--timeout", "12", "--", python, "-m", "korix_adapter.stratus_validate", "--catalog", catalog, "--source", os.Getenv("KORIX_STRATUS_SOURCE"), "--max-steps", "4", "--max-seconds", "10", "--max-attempts", attempts, "--http-contract", contract}

			if actual {
				for i, v := range arguments {
					if v == "korix_adapter.stratus_validate" {
						arguments[i] = "korix_adapter.stratus_driver"
					}
				}
			}
			cmd := exec.CommandContext(c, python, arguments...)
			cmd.Env = append(os.Environ(), "KORIX_TASK=Repair with scoped tools then submit.")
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
			t.Cleanup(func() {
				if p.stderr.Len() > 0 {
					t.Log(p.stderr.String())
				}
			})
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
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	report, err := runner.RunExperiment(ctx, s, "native-exp", 1, budget, factory, func(a runner.ExperimentAttempt) error {
		records++
		raw, e := json.Marshal(a)
		if e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(root, a.ID+".json"), raw, 0600)
	})
	if mode != "pass" {
		if mode == "exhausted" {
			if err != nil || report.Passed || len(report.Attempts) != 1 || !hostUsed.Server.Submitted() || apps[0].mutations != 1 || providerCalls.Load() != 4 {
				t.Fatal("exhausted flow", report, err, apps[0].mutations, providerCalls.Load())
			}
		} else {
			if err == nil || report.Passed || hostUsed.Server.Submitted() {
				t.Fatal("unknown/refusal must stop", report, err)
			}
			wantMutations := 0
			wantCalls := 2
			if mode == "http-unknown" || mode == "rollback-refused" {
				wantMutations = 1
				wantCalls = 4
			}
			if apps[0].mutations != wantMutations || providerCalls.Load() != int32(wantCalls) {
				t.Fatal("retried after unknown", apps[0].mutations, providerCalls.Load())
			}
		}
		return
	}
	if err != nil || !report.Passed || len(report.Attempts) != 1 || records != 1 || verifications != 1 {
		t.Fatal(report, err, records, verifications)
	}
	if len(feedbacks) != 1 || feedbacks[0] != experiment.FeedbackNone {
		t.Fatal(feedbacks)
	}
	if !apps[0].torn || apps[0].mutations != 3 {
		t.Fatal("three visible mutations and teardown required", apps[0].mutations)
	}
	if providerCalls.Load() != 7 || budget.Remaining().MaxCalls != 0 {
		t.Fatal("summaries/retries not charged", providerCalls.Load(), budget.Remaining())
	}
	if budget.Remaining().MaxSteps > 70 {
		t.Fatal("observations/readbacks/rollback not charged", budget.Remaining())
	}
	usage := servers[0].PhaseUsage()
	if !usage.DiagnosisSubmitted || usage.Current != "submitted" || usage.Repair.ModelCalls != 6 || usage.Diagnosis.ModelCalls != 1 {
		t.Fatal(usage)
	}
}

type validateSim struct {
	*diagnosisSim
	mode         string
	observations int
}

func (s *validateSim) ServiceStatus(context.Context) (string, error) {
	return `{"running":true,"status":"running"}`, nil
}
func (s *validateSim) HTTPGet(ctx context.Context, path string) (string, error) {
	s.observations++
	if s.mode == "http-unknown" && s.observations == 2 {
		return "{}", nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", s.srv.URL+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := json.Marshal(map[string]any{"status": resp.StatusCode, "body": "", "truncated": false})
	return string(raw), nil
}

func (s *validateSim) SetEnv(ctx context.Context, key, value string) (string, error) {
	if s.mode == "rollback-refused" && value == "broken" {
		return "", errors.New("test refusal before restore")
	}
	return s.diagnosisSim.SetEnv(ctx, key, value)
}
