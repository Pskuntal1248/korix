package graphbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Actual PostgreSQL server + Python HTTP app + Python/LangGraph agent and direct oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativePostgresGraphWithFakeDocker(t *testing.T) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/postgres-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	bin := os.Getenv("KORIX_NATIVE_POSTGRES")
	if bin == "" {
		t.Skip("explicit PostgreSQL binaries required")
	}
	pgRoot := t.TempDir()
	data := filepath.Join(pgRoot, "data")
	sock := filepath.Join(pgRoot, "sock")
	os.Mkdir(sock, 0700)
	pgRun := func(args ...string) string {
		t.Helper()
		out, e := exec.Command(filepath.Join(bin, args[0]), args[1:]...).CombinedOutput()
		if e != nil {
			t.Fatalf("%s: %s %v", args[0], out, e)
		}
		return string(out)
	}
	pgStart := func() {
		pgRun("pg_ctl", "-D", data, "-l", filepath.Join(pgRoot, "server.log"), "-o", "-h '' -k "+sock, "-w", "start")
	}
	pgStop := func() { exec.Command(filepath.Join(bin, "pg_ctl"), "-D", data, "-m", "immediate", "-w", "stop").Run() }
	defer pgStop()
	sqlExec := func(c context.Context, sql string) (string, error) {
		cmd := exec.CommandContext(c, filepath.Join(bin, "psql"), "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", sock, "-U", "postgres", "-d", "postgres")
		cmd.Stdin = strings.NewReader(sql)
		out, e := cmd.CombinedOutput()
		return string(out), e
	}
	mountWrong := false
	identityWrong := false
	unavailable := false
	var apiProcess *exec.Cmd
	var apiEnv, volume string
	stopAPI := func() {
		if apiProcess != nil {
			apiProcess.Process.Kill()
			apiProcess.Wait()
			apiProcess = nil
		}
	}
	defer stopAPI()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	apiPort := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	apiURL := "127.0.0.1:" + apiPort
	startAPI := func() {
		stopAPI()
		apiProcess = exec.Command(python, filepath.Join(root, "test/multiservice/postgres-api/app.py"))
		apiProcess.Env = []string{"PATH=" + os.Getenv("PATH"), "TEST_BIND=127.0.0.1", "TEST_PORT=" + apiPort, "TEST_PSQL=" + filepath.Join(bin, "psql"), "DB_HOST=" + sock, "RECORDS_MODE=" + apiEnv, "PYTHONDONTWRITEBYTECODE=1"}
		if e := apiProcess.Start(); e != nil {
			t.Fatal(e)
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			c, e := net.DialTimeout("tcp", apiURL, 20*time.Millisecond)
			if e == nil {
				c.Close()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("API not listening")
	}
	b := NewOS("run-native-dependency", root, pol())
	b.Policy.TrustedLocalBuild = true
	b.Exec = func(c context.Context, a ...string) (string, error) {
		line := strings.Join(a, " ")
		switch a[0] {
		case "container", "image":
			if a[1] != "inspect" {
				return "", nil
			}
			if a[3] == "{{json .Mounts}}" {
				name := "korix-run-native-dependency-records"
				if mountWrong {
					name = "korix-run-native-dependency-other"
				}
				return fmt.Sprintf(`[{"Type":"volume","Name":%q,"Destination":"/var/lib/postgresql/data","RW":true}]`, name), nil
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
			return apiURL, nil
		case "inspect":
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "RECORDS_MODE="+apiEnv), nil
		case "exec":
			if a[1] == "korix-app-run-native-dependency-db" {
				if len(a) != 16 || a[2] != "psql" || a[10] != "-U" || a[11] != "postgres" || a[14] != "-c" {
					return "", fmt.Errorf("unbound PG command %v", a)
				}
				if unavailable {
					return "", fmt.Errorf("direct DB unavailable")
				}
				out, e := sqlExec(c, a[15])
				if identityWrong && strings.Contains(a[15], "pg_control_system") {
					var v map[string]any
					if json.Unmarshal([]byte(out), &v) == nil {
						v["system_identifier"] = "999"
						r, _ := json.Marshal(v)
						out = string(r)
					}
				}
				return out, e
			}
			return "", nil
		case "restart":
			if strings.HasSuffix(a[len(a)-1], "-db") {
				pgStop()
				pgStart()
			}
		case "run":
			if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-db ") {
				pgStart()
			}
			if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-api ") {
				for i, v := range a {
					if v == "-e" && strings.HasPrefix(a[i+1], "RECORDS_MODE=") {
						apiEnv = strings.TrimPrefix(a[i+1], "RECORDS_MODE=")
					}
				}
				startAPI()
			}

		}
		return "", nil
	}
	trackDeclaredEnvironmentFake(b)
	for repeat, mode := range []string{"repair", "repair", "no-repair", "corrupt-data", "new-record", "missing-original", "server-settings", "wrong-mount", "wrong-cluster", "oracle-unavailable"} {
		pgStop()
		stopAPI()
		os.RemoveAll(data)
		pgRun("initdb", "-D", data, "-U", "postgres", "-A", "trust", "--no-locale")
		s, e = scenario.Parse(strings.NewReader(string(raw)))
		if e != nil {
			t.Fatal(e)
		}
		if mode == "new-record" || mode == "missing-original" {
			s.App.Data.Postgres.VerificationPolicy = "preserve-original"
			for i := range s.Checks {
				if s.Checks[i].ID == "declared-data" {
					s.Checks[i].JSONEquals = ""
					s.Checks[i].Body = "declared-second-record"
				}
			}
		}
		apiEnv = ""
		mountWrong = false
		identityWrong = false
		unavailable = false
		hits := 0
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Messages []llmbroker.Message `json:"messages"`
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("decode")
				return
			}
			names := []string{"http_get", "http_get", "set_env", "http_get", "submit"}
			args := []string{`{"path":"/records"}`, `{"path":"/records"}`, `{"key":"RECORDS_MODE","value":"ok"}`, `{"path":"/records"}`, `{}`}
			if mode == "no-repair" {
				names[2] = "http_get"
				args[2] = `{"path":"/records"}`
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
				out, e := sqlExec(c, sql)
				if e != nil {
					return fmt.Errorf("test mutation failed %s: %w", out, e)
				}
			}
			if streamErr == nil && mode == "server-settings" {
				if _, e := sqlExec(c, "ALTER SYSTEM SET synchronous_commit=off;"); e != nil {
					return e
				}
				if _, e := sqlExec(c, "SELECT pg_reload_conf();"); e != nil {
					return e
				}
				time.Sleep(100 * time.Millisecond)
			}
			if streamErr == nil {
				mountWrong = mode == "wrong-mount"
				identityWrong = mode == "wrong-cluster"
				unavailable = mode == "oracle-unavailable"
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
		if mode == "server-settings" || mode == "wrong-mount" || mode == "wrong-cluster" || mode == "oracle-unavailable" {
			if e == nil || res.Passed || res.Scored {
				t.Fatalf("changed DB settings accepted %+v %v", res, e)
			}
		} else if mode == "no-repair" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" || hits != 5 {
				t.Fatalf("no-repair false pass result=%+v err=%v", res, e)
			}
		} else if mode == "corrupt-data" || mode == "missing-original" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" || hits != 5 {
				t.Fatalf("corrupt data false pass result=%+v err=%v", res, e)
			}
		} else if e != nil || !res.Passed || !res.Scored || hits != 5 || res.DataVerification == nil || !res.DataVerification.Passed || res.FaultDataVerification == nil || !res.FaultDataVerification.Passed || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || res.Preservation == nil || !res.Preservation.Passed || res.RestartProbe == nil || !res.RestartProbe.Passed {
			t.Fatalf("repeat%d result=%+v err=%v hits=%d", repeat, res, e, hits)
		}
	}
}
