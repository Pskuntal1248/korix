package graphbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	"go.yaml.in/yaml/v3"
)

// Actual Python graph + broker/gateway + graph runner + local SQLite oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativeCPUQuotaGraphWithFakeDocker(t *testing.T) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/cpu-quota-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}

	s.Agent.Tools = append(s.Agent.Tools, "service_metrics")
	profile, e := yaml.Marshal(map[string]any{"apiVersion": "korix/onboarding-v1alpha1", "name": s.Metadata.Name, "compose": s.App.Compose.File, "primary": s.App.Compose.Service, "incident": scenario.Incident{ID: "dependency-cpu-quota", Version: "1", Target: "db", Key: "cpu", Value: "0.05", ExpectedCheck: "up"}, "agent": s.Agent, "checks": s.Checks, "preserve": s.Preserve, "data": s.App.Data, "restart": s.RestartProbe, "limits": s.Limits})
	if e != nil {
		t.Fatal(e)
	}
	pp := filepath.Join(t.TempDir(), "owned.yaml")
	if e = os.WriteFile(pp, profile, 0600); e != nil {
		t.Fatal(e)
	}
	compile := exec.Command("go", "run", "./cmd/korix", "onboard", "--project", root, "--runtime-policy", filepath.Join(root, "test/multiservice/runtime-policy.json"), "--scenario", pp)
	compile.Dir = root
	raw, e = compile.Output()
	if e != nil {
		t.Fatal("public onboarding", e)
	}
	s, e = scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	var dbEnv, volume string
	database := filepath.Join(t.TempDir(), "records.sqlite")
	reserve := func() string {
		ln, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer ln.Close()
		return strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	}
	dbPort, apiPort := reserve(), reserve()
	var quota atomic.Int64
	quota.Store(1000000000)
	proxy, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer proxy.Close()
	go func() {
		for {
			client, e := proxy.Accept()
			if e != nil {
				return
			}
			go func() {
				defer client.Close()
				if quota.Load() < 1000000000 {
					time.Sleep(650 * time.Millisecond)
				}
				up, e := net.DialTimeout("tcp", "127.0.0.1:"+dbPort, time.Second)
				if e != nil {
					return
				}
				defer up.Close()
				client.SetDeadline(time.Now().Add(3 * time.Second))
				up.SetDeadline(time.Now().Add(3 * time.Second))
				go io.Copy(up, client)
				io.Copy(client, up)
			}()
		}
	}()
	proxyPort := strconv.Itoa(proxy.Addr().(*net.TCPAddr).Port)
	var dbProcess *exec.Cmd
	stopDB := func() {
		if dbProcess != nil {
			dbProcess.Process.Kill()
			dbProcess.Wait()
			dbProcess = nil
		}
	}
	defer stopDB()
	startProcess := func(script, port string, env ...string) *exec.Cmd {
		cmd := exec.Command(python, filepath.Join(root, script))
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, append([]string{"TEST_BIND=127.0.0.1", "TEST_PORT=" + port, "PYTHONDONTWRITEBYTECODE=1"}, env...)...)
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			c, e := net.DialTimeout("tcp", "127.0.0.1:"+port, 50*time.Millisecond)
			if e == nil {
				c.Close()
				return cmd
			}
			time.Sleep(10 * time.Millisecond)
		}
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatal("actual fixture listener did not start")
		return nil
	}
	apiProcess := startProcess("test/multiservice/tcp-api/app.py", apiPort, "DB_HOST=127.0.0.1", "DB_PORT="+proxyPort)
	defer func() { apiProcess.Process.Kill(); apiProcess.Wait() }()
	b := NewOS("run-native-dependency", root, pol())
	b.ResourceReader = nil
	b.Policy.TrustedLocalBuild = true
	b.Exec = func(c context.Context, a ...string) (string, error) {
		line := strings.Join(a, " ")
		switch a[0] {
		case "stats":
			return `{"id":"` + strings.Repeat("a", 64) + `","cpu":"2.5%","memory":"2MiB / 256MiB","pids":"3"}`, nil
		case "network":
			if a[1] == "inspect" {
				return `{"korix.run":"run-native-dependency","korix.managed":"true"}`, nil
			}
		case "update":
			if a[1] != "--cpus" || a[len(a)-1] != "korix-app-run-native-dependency-db" {
				return "", fmt.Errorf("escaped quota update")
			}
			n, e := strconv.ParseFloat(a[2], 64)
			if e != nil {
				return "", e
			}
			quota.Store(int64(n * 1e9))
		case "container", "image":
			if a[1] != "inspect" {
				return "", nil
			}
			if a[3] == metricsInspect {
				return `{"id":"` + strings.Repeat("a", 64) + `","labels":{"korix.run":"run-native-dependency","korix.managed":"true","korix.role":"app"},"memory":268435456,"nano_cpus":` + strconv.FormatInt(quota.Load(), 10) + `,"pids_limit":32,"running":true}`, nil
			}
			if a[3] == "{{json .Config.Labels}}" {
				return `{"korix.run":"run-native-dependency","korix.managed":"true"}`, nil
			}
			if a[3] == "{{json .HostConfig.NanoCPUs}}" {
				return strconv.FormatInt(quota.Load(), 10), nil
			}
			if a[3] == dockercli.InvariantFormat {
				extra := "\nnetwork \"korix-net-run-native-dependency\""

				n := int64(1000000000)
				if strings.HasSuffix(a[len(a)-1], "-db") {
					n = quota.Load()
				}
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":1,"nano_cpus":` + strconv.FormatInt(n, 10) + `,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}` + extra, nil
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
			return "127.0.0.1:" + apiPort, nil
		case "inspect":
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "RECORDS_MODE="+dbEnv), nil
		case "exec":
			if a[1] != "korix-relay-run-native-dependency-db" || a[len(a)-2] != "db" || a[len(a)-1] != "8081" {
				return "", fmt.Errorf("wrong fixed probe")
			}
			conn, e := net.DialTimeout("tcp", "127.0.0.1:"+dbPort, time.Second)
			if e != nil {
				return "", &dockercli.ExitError{Code: 3}
			}
			conn.Close()
		case "rm":
			if a[len(a)-1] == "korix-app-run-native-dependency-db" {
				stopDB()
			}
		case "run":
			if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-db ") {
				for i, v := range a {
					if v == "-e" && strings.HasPrefix(a[i+1], "RECORDS_MODE=") {
						dbEnv = strings.TrimPrefix(a[i+1], "RECORDS_MODE=")

					}
				}

				stopDB()
				dbProcess = startProcess("test/multiservice/tcp-db/app.py", dbPort, "TEST_DATABASE="+database, "RECORDS_MODE="+dbEnv)
			}
			// Run only the FIXED controller SQLite helper against this test's temp DB.
			// Only these authored test app processes and the fixed helper execute locally.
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
	for repeat, mode := range []string{"repair", "repair", "no-repair", "corrupt-data", "new-record", "missing-original"} {
		s, e = scenario.Parse(strings.NewReader(string(raw)))
		if e != nil {
			t.Fatal(e)
		}
		quota.Store(1000000000)
		s.App.Data.Seed.VerificationPolicy = ""
		if mode == "new-record" || mode == "missing-original" {
			s.App.Data.Seed.VerificationPolicy = "preserve-original"
			for i := range s.Checks {
				if s.Checks[i].ID == "declared-data" {
					s.Checks[i].JSONEquals = ""
					s.Checks[i].Body = "seed-v1"
				}
			}
		}
		os.Remove(database)
		stopDB()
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

			if hits == 2 {
				last := req.Messages[len(req.Messages)-1]
				if !strings.Contains(last.Content, "configured_nano_cpus") || !strings.Contains(last.Content, "50000000") || !strings.Contains(last.Content, "cpu_percent") {
					t.Error("numeric reduced quota observation missing", last.Content)
				}
			}
			names := []string{"http_get", "service_metrics", "restore_service_cpu", "http_get", "submit"}
			args := []string{`{"path":"/records"}`, `{"service":"db"}`, `{"service":"db"}`, `{"path":"/records"}`, `{}`}
			if mode == "no-repair" {
				names[2] = "service_status"
				args[2] = `{"service":"db"}`
			}
			if mode == "wrong-repair" {
				args[2] = `{"service":"db","key":"RECORDS_MODE","value":"still-broken"}`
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
					sql = "DELETE FROM records WHERE id=2"
				}
				out, e := exec.CommandContext(c, python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute(sys.argv[2]);c.commit();c.close()`, database, sql).CombinedOutput()
				if e != nil {
					return fmt.Errorf("test mutation failed %s: %w", out, e)
				}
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
		if mode == "no-repair" || mode == "wrong-repair" {
			if res.DataVerification == nil || !res.DataVerification.Passed {
				t.Fatal("failed operation lost data evidence")
			}
			if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" || hits != 5 || res.Verdict == nil || res.Verdict.Passed {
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
