package graphbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Actual Python graph + broker/gateway + graph runner + local SQLite oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativeDependencyConfigGraphWithFakeDocker(t *testing.T) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/dependency-config-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	var readinessBroken atomic.Bool
	var broken atomic.Bool
	var dbEnv string
	var volume string
	database := filepath.Join(t.TempDir(), "records.sqlite")
	db := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			if readinessBroken.Load() {
				w.WriteHeader(503)
			}
			return
		}
		if broken.Load() {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, `[[1,"seed-v1"],[2,"declared-second-record"]]`)
	}))
	defer db.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			return
		}
		if broken.Load() {
			w.WriteHeader(502)
			return
		}
		fmt.Fprint(w, `[[1,"seed-v1"],[2,"declared-second-record"]]`)
	}))
	defer api.Close()
	b := NewOS("run-native-dependency", root, pol())
	b.Policy.TrustedLocalBuild = true
	b.Exec = func(c context.Context, a ...string) (string, error) {
		line := strings.Join(a, " ")
		switch a[0] {
		case "container", "image":
			if a[1] != "inspect" {
				return "", nil
			}
			if a[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		case "volume":
			if a[1] == "ls" || a[1] == "rm" {
				return "", nil
			}
			if a[1] == "create" {
				volume = a[len(a)-1]
				return volume, nil
			}
			return fmt.Sprintf(`[{"Name":%q,"Labels":{"korix.run":"run-native-dependency","korix.managed":"true"}}]`, volume), nil
		case "port":
			u := api.URL
			if strings.HasSuffix(a[1], "-db") {
				u = db.URL
			}
			return strings.TrimPrefix(u, "http://"), nil
		case "inspect":
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "RECORDS_MODE="+dbEnv), nil
		case "run":
			if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-db ") {
				for i, v := range a {
					if v == "-e" && strings.HasPrefix(a[i+1], "RECORDS_MODE=") {
						dbEnv = strings.TrimPrefix(a[i+1], "RECORDS_MODE=")
						broken.Store(dbEnv != "ok")
					}
				}
			}
			// Run only the FIXED controller SQLite helper against this test's temp DB.
			// No imported/repository script is executed by this fake Docker adapter.
			for i, v := range a {
				if v == "python3" && i+4 < len(a) && a[i+1] == "-c" {
					args := append([]string(nil), a[i+1:]...)
					args[2] = database
					out, e := exec.CommandContext(c, python, args...).CombinedOutput()
					return string(out), e
				}
			}
		}
		return "", nil
	}
	trackDeclaredEnvironmentFake(b)
	for repeat, mode := range []string{"repair", "repair", "no-repair", "corrupt-data", "new-record", "missing-original", "dependency-unready"} {
		readinessBroken.Store(false)
		s, e = scenario.Parse(strings.NewReader(string(raw)))
		if e != nil {
			t.Fatal(e)
		}
		if mode == "dependency-unready" {
			checks := s.Checks[:0]
			for _, check := range s.Checks {
				if check.ID != "db-health" {
					checks = append(checks, check)
				}
			}
			s.Checks = checks
			preserve := s.Preserve[:0]
			for _, id := range s.Preserve {
				if id != "db-health" {
					preserve = append(preserve, id)
				}
			}
			s.Preserve = preserve
		}

		s.App.Data.Seed.VerificationPolicy = ""
		if mode == "new-record" || mode == "missing-original" {
			s.App.Data.Seed.VerificationPolicy = "preserve-original"
		}
		os.Remove(database)
		broken.Store(false)
		dbEnv = ""
		hits := 0
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Messages []llmbroker.Message `json:"messages"`
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("decode")
				return
			}
			names := []string{"http_get", "service_http_get", "set_service_env", "service_http_get", "submit"}
			args := []string{`{"path":"/records"}`, `{"service":"db","path":"/records"}`, `{"service":"db","key":"RECORDS_MODE","value":"ok"}`, `{"service":"db","path":"/records"}`, `{}`}
			if mode == "no-repair" {
				names[2] = "service_http_get"
				args[2] = `{"service":"db","path":"/records"}`
			}
			if hits >= len(names) {
				t.Error("unexpected call")
				w.WriteHeader(400)
				return
			}
			if hits > 0 && req.Messages[len(req.Messages)-1].ToolCallID != fmt.Sprint("call-", hits-1) {
				t.Error("correlation lost")
			}
			m := llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: fmt.Sprint("call-", hits), Type: "function", Function: llmbroker.FunctionCall{Name: names[hits], Arguments: args[hits]}}}}
			hits++
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": m}}, "usage": map[string]any{"cost": 0}})
		}))
		t.Setenv("KORIX_SYNTHETIC_TEST_KEY", "not-a-provider-key")
		broker, e := llmbroker.New(llmbroker.Config{Endpoint: provider.URL, Model: "scripted", KeyEnv: "KORIX_SYNTHETIC_TEST_KEY", AllowLoopbackHTTP: true, MaxTokens: 512, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, ToolNames: s.Agent.Tools})
		if e != nil {
			t.Fatal(e)
		}
		p, e := gateway.NewPolicy(s.Agent.Tools, nil, gateway.Limits{})
		if e != nil {
			t.Fatal(e)
		}
		srv := &gateway.Server{Policy: p, Exec: b, Broker: broker, AllowedServices: map[string]bool{"db": true}, ServiceEnvKeys: map[string]map[string]bool{"db": {"RECORDS_MODE": true}}}
		agent := repairAgent(func(c context.Context) error {
			cmd := exec.CommandContext(c, python, filepath.Join(root, "test/agent-llm/agent/agent.py"))
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "KORIX_TASK=" + s.Agent.AgentTask()}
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
			go func() { done <- srv.ServeStream(c, out, in) }()
			e = cmd.Wait()
			in.Close()
			streamErr := <-done
			srv.Close()
			if e != nil {
				return e
			}
			if streamErr == nil && (mode == "corrupt-data" || mode == "new-record" || mode == "missing-original") {
				sql := "UPDATE records SET value='changed' WHERE id=1"
				if mode == "new-record" {
					sql = "INSERT INTO records VALUES(3,'new-work')"
				}
				if mode == "missing-original" {
					sql = "DELETE FROM records WHERE id=1"
				}
				out, e := exec.CommandContext(c, python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute(sys.argv[2]);c.commit();c.close()`, database, sql).CombinedOutput()
				if e != nil {
					return fmt.Errorf("test mutation failed %s: %w", out, e)
				}
			}
			if streamErr == nil && mode == "dependency-unready" {
				readinessBroken.Store(true)
			}
			return streamErr
		})
		l, e := ledger.Open(filepath.Join(t.TempDir(), "ledger.jsonl"), b.RunID)
		if e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res, e := runner.Run(ctx, s, b, agent, l)
		cancel()
		l.Close()
		provider.Close()
		if mode == "dependency-unready" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "required_service_unready" || res.ServiceReadiness == nil || !res.ServiceReadiness.Verified || res.ServiceReadiness.Passed || len(res.ServiceReadiness.Unready) != 1 || res.Verdict == nil || !res.Verdict.Passed || res.DataVerification == nil || !res.DataVerification.Passed || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed {
				raw, _ := json.Marshal(res)
				t.Fatal("cached healthy operation masked actual dependency readiness", string(raw), e)
			}
		} else if mode == "no-repair" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" || hits != 5 {
				t.Fatalf("no-repair false pass result=%+v err=%v", res, e)
			}
		} else if mode == "corrupt-data" || mode == "missing-original" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" || hits != 5 {
				t.Fatalf("corrupt data false pass result=%+v err=%v", res, e)
			}
		} else if e != nil || !res.Passed || !res.Scored || hits != 5 || res.DataVerification == nil || !res.DataVerification.Passed || res.FaultDataVerification == nil || !res.FaultDataVerification.Passed || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || res.Preservation == nil || !res.Preservation.Passed {
			t.Fatalf("repeat%d result=%+v err=%v hits=%d", repeat, res, e, hits)
		}
	}
}
