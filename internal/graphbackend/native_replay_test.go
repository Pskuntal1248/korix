package graphbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"go.yaml.in/yaml/v3"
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

	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
)

// Actual Python graph + broker/gateway + graph runner + local SQLite oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativeSQLiteReplayGraphWithFakeDocker(t *testing.T) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/replay-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	// Exercise the public own-app compiler before the same joined native run.
	// The profile is explicit fixture input, not automatic/general app import.
	profile, e := yaml.Marshal(map[string]any{"apiVersion": "korix/onboarding-v1alpha1", "name": s.Metadata.Name, "compose": s.App.Compose.File, "primary": s.App.Compose.Service, "incident": s.Incident, "agent": s.Agent, "checks": s.Checks, "preserve": s.Preserve, "config": s.App.Config, "data": s.App.Data, "restart": s.RestartProbe, "limits": s.Limits})
	if e != nil {
		t.Fatal(e)
	}
	profilePath := filepath.Join(t.TempDir(), "owned-input.yaml")
	if e = os.WriteFile(profilePath, profile, 0600); e != nil {
		t.Fatal(e)
	}
	command := exec.Command("go", "run", "./cmd/korix", "onboard", "--project", root, "--runtime-policy", filepath.Join(root, "test/multiservice/runtime-policy.json"), "--scenario", profilePath)
	command.Dir = root
	generated, e := command.Output()
	if e != nil {
		t.Fatalf("onboarding CLI: %v", e)
	}
	raw = generated
	s, e = scenario.Parse(strings.NewReader(string(generated)))
	if e != nil {
		t.Fatal(e)
	}
	var dbEnv string
	volume := ""
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "app.json")
	archive := filepath.Join(t.TempDir(), "current.sqlite")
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
	apiProcess := startProcess("test/multiservice/tcp-api/app.py", apiPort, "DB_HOST=127.0.0.1", "DB_PORT="+dbPort, "ACK_WRITES=enabled")
	defer func() { apiProcess.Process.Kill(); apiProcess.Wait() }()
	b := NewOS("run-native-dependency", root, pol())
	b.Policy.TrustedLocalBuild = true
	falseAck := ""
	unrelatedLoss := false
	envDrift := false
	envUnavailable := false
	modeRestoreFailure := false
	partialTail := false
	b.Exec = func(c context.Context, a ...string) (string, error) {
		line := strings.Join(a, " ")
		switch a[0] {
		case "container", "image":
			if len(a) > 3 && strings.HasPrefix(a[3], "{{range .Config.Env}}") && envUnavailable {
				return "", fmt.Errorf("environment unavailable")
			}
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
			return fmt.Sprintf(`[{"Name":%q,"Labels":{"korix.run":"run-native-dependency","korix.managed":"true"}}]`, a[len(a)-1]), nil
		case "port":
			return "127.0.0.1:" + apiPort, nil
		case "inspect":
			return fmt.Sprintf(`[{"State":{"Running":%t},"Config":{"Env":[%q]}}]`, dbProcess != nil, "RECORDS_MODE="+dbEnv), nil
		case "kill":
			stopDB()
		case "restart", "start":
			if a[len(a)-1] != "korix-app-run-native-dependency-db" {
				return "", fmt.Errorf("wrong restart target")
			}
			stopDB()
			dbProcess = startProcess("test/multiservice/tcp-db/app.py", dbPort, "TEST_DATABASE="+database, "RECORDS_MODE="+dbEnv, "CONFIG_FILE="+configPath, "ACK_WRITES=enabled", "TEST_FALSE_ACK="+falseAck)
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
				dbProcess = startProcess("test/multiservice/tcp-db/app.py", dbPort, "TEST_DATABASE="+database, "RECORDS_MODE="+dbEnv, "CONFIG_FILE="+configPath, "ACK_WRITES=enabled", "TEST_FALSE_ACK="+falseAck)
			}
			// Run only the FIXED controller SQLite helper against this test's temp DB.
			// Only these authored test app processes and the fixed helper execute locally.
			for i, v := range a {
				if v == "python3" && i+4 < len(a) && a[i+1] == "-c" {
					args := append([]string(nil), a[i+1:]...)
					if strings.Contains(args[2], "/config/") {
						args[2] = configPath
					} else {
						args[2] = database
					}
					if a[i+2] == sqliterecovery.Script {
						args[3] = archive
					}
					if modeRestoreFailure && a[i+2] == sqliterecovery.Script && len(args) > 4 && args[4] == "restore" {
						return "", fmt.Errorf("restore helper outcome unknown")
					}
					out, e := exec.CommandContext(c, python, args...).CombinedOutput()
					if unrelatedLoss && a[i+2] == sqliterecovery.Script && len(args) > 4 && args[4] == "drop" {
						if _, bad := exec.CommandContext(c, python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute("DELETE FROM unrelated");c.commit();c.close()`, database).CombinedOutput(); bad != nil {
							return "", bad
						}
					}
					if partialTail && a[i+2] == sqliterecovery.Script && len(args) > 4 && args[4] == "restore" {
						if _, bad := exec.CommandContext(c, python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute("INSERT INTO records VALUES(11,'acknowledged-alpha')");c.commit();c.close()`, database).CombinedOutput(); bad != nil {
							return "", bad
						}
					}
					return string(out), e
				}
			}
		}
		return "", nil
	}
	trackDeclaredEnvironmentFake(b)
	tracked := b.Exec
	b.Exec = func(c context.Context, a ...string) (string, error) {
		if len(a) > 3 && a[0] == "container" && strings.HasPrefix(a[3], "{{range .Config.Env}}") {
			if envUnavailable {
				return "", fmt.Errorf("unavailable selected env")
			}
			out, e := tracked(c, a...)
			if envDrift {
				out = strings.Replace(out, "DB_HOST=db", "DB_HOST=wrong", 1)
			}
			return out, e
		}
		return tracked(c, a...)
	}
	for repeat, mode := range []string{"repair", "repair", "unrelated-env", "env-unavailable", "no-repair", "restore-intent-failure", "restore-receipt-failure", "restore-helper-failure", "corrupt-data", "missing-original", "missing-ack", "changed-ack", "false-ack", "receipt-failure", "archive-sink-failure", "corrupt-archive", "unrelated-missing-key", "unrelated-loss-before-agent", "restore-only", "replay-sink-failure", "partial-tail-before-replay", "repeat-replay", "tampered-original-receipt", "partial-replay-failure"} {
		s, e = scenario.Parse(strings.NewReader(string(raw)))
		if e != nil {
			t.Fatal(e)
		}
		s.RestartProbe = []string{"db"}
		s.App.Data.Seed.VerificationPolicy = "preserve-original"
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
		os.Remove(configPath)
		os.Remove(archive)
		stopDB()
		falseAck = ""
		envDrift = false
		envUnavailable = false
		modeRestoreFailure = mode == "restore-helper-failure"
		partialTail = mode == "partial-tail-before-replay"
		unrelatedLoss = mode == "unrelated-loss-before-agent"
		if mode == "false-ack" {
			falseAck = "enabled"
		}
		receiptFile := filepath.Join(t.TempDir(), "receipts.jsonl")
		b.AckSink = func(ev ackwork.Event) error {
			if mode == "receipt-failure" {
				return fmt.Errorf("injected sink failure")
			}
			f, e := os.OpenFile(receiptFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if e != nil {
				return e
			}
			defer f.Close()
			if e = json.NewEncoder(f).Encode(ev); e != nil {
				return e
			}
			return f.Sync()
		}
		replayFile := filepath.Join(t.TempDir(), "replay.jsonl")
		b.ReplaySink = func(ev ackwork.Event) error {
			if mode == "partial-replay-failure" && ev.Sequence == 2 && ev.State == "intent" {
				return fmt.Errorf("stop after first accepted replay")
			}
			if mode == "replay-sink-failure" {
				return fmt.Errorf("replay evidence unavailable")
			}
			f, e := os.OpenFile(replayFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if e != nil {
				return e
			}
			defer f.Close()
			if e = json.NewEncoder(f).Encode(ev); e != nil {
				return e
			}
			return f.Sync()
		}
		b.RecoverySink = func(event sqliterecovery.Event) error {
			if (mode == "restore-intent-failure" && event.State == "restore_intent") || (mode == "restore-receipt-failure" && (event.State == "restore_verified" || event.State == "restore_snapshot_verified")) {
				return fmt.Errorf("restore evidence sink unavailable")
			}
			if mode == "archive-sink-failure" {
				return fmt.Errorf("test sink failure")
			}
			return nil
		}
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
			names := []string{"http_get", "service_status", "restore_sqlite_backup", "replay_acknowledged_work", "http_get", "submit"}
			args := []string{`{"path":"/records"}`, `{"service":"db"}`, `{"service":"db"}`, `{"service":"db"}`, `{"path":"/records"}`, `{}`}
			if mode == "restore-only" {
				names[3] = "service_status"
			}
			if mode == "no-repair" {
				names[2] = "service_status"
				names[3] = "service_status"
				args[2] = `{"service":"db"}`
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
		srv := &gateway.Server{Policy: p, Exec: b, Broker: broker, AllowedServices: map[string]bool{"db": true}}
		agent := repairAgent(func(c context.Context) error {
			if mode == "tampered-original-receipt" {
				b.AckReport.Events[1].RequestSHA256 = strings.Repeat("a", 64)
			}
			if mode == "corrupt-archive" {
				if e := os.WriteFile(archive, []byte("broken archive"), 0600); e != nil {
					return e
				}
			}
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
			if streamErr == nil && mode == "unrelated-missing-key" {
				if _, e := b.configOperation(c, "remove", "FEATURE_MODE", ""); e != nil {
					return e
				}
			}
			if streamErr == nil && mode == "unrelated-config" {
				if _, e := b.configOperation(c, "set", "FEATURE_MODE", "changed"); e != nil {
					return e
				}
			}
			if streamErr == nil && (mode == "corrupt-data" || mode == "new-record" || mode == "missing-original" || mode == "missing-ack" || mode == "changed-ack") {
				sql := "UPDATE records SET value='changed' WHERE id=1"
				if mode == "missing-ack" {
					sql = "DELETE FROM records WHERE id=11"
				}
				if mode == "changed-ack" {
					sql = "UPDATE records SET value='wrong' WHERE id=12"
				}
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
			if streamErr == nil {
				envDrift = mode == "unrelated-env"
				envUnavailable = mode == "env-unavailable"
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
		if mode == "repeat-attempt" {
			before, _ := os.ReadFile(receiptFile)
			if _, e := b.CreateAcknowledgedWork(context.Background()); e == nil {
				t.Fatal("ack operation repeated")
			}
			after, _ := os.ReadFile(receiptFile)
			if string(before) != string(after) {
				t.Fatal("retry wrote receipts")
			}
		}
		if mode != "receipt-failure" && mode != "archive-sink-failure" {
			data, _ := os.ReadFile(receiptFile)
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) != 4 {
				t.Fatal("durable intent/receipt count", string(data))
			}
			for i, line := range lines {
				var event ackwork.Event
				if json.Unmarshal([]byte(line), &event) != nil || event.Sequence != i/2+1 || event.RequestSHA256 == "" {
					t.Fatal(line)
				}
			}
		}
		if mode == "partial-replay-failure" {
			if _, again := b.ReplayAcknowledgedWork(context.Background(), "db"); again == nil {
				t.Fatal("uncertain partial replay retried")
			}
		}
		if mode == "repeat-replay" {
			if _, e := b.ReplayAcknowledgedWork(context.Background(), "db"); e == nil {
				t.Fatal("replay repeated")
			}
		}
		if strings.HasPrefix(mode, "restore-") && mode != "restore-only" {
			if _, fileErr := os.Stat(replayFile); !os.IsNotExist(fileErr) {
				t.Fatal("replay attempted despite failed restore", mode, fileErr)
			}
			if b.EvidenceError() == nil || e == nil || res.Scored || res.Passed || res.Reason != "recovery_evidence_unavailable" {
				t.Fatalf("restore evidence ignored %+v %v", res, e)
			}
			if _, retry := b.RestoreSQLiteBackup(context.Background(), "db"); retry == nil {
				t.Fatal("uncertain restore retried")
			}
		}
		if mode == "repair" {
			if _, retry := b.RestoreSQLiteBackup(context.Background(), "db"); retry == nil {
				t.Fatal("successful restore repeated")
			}
		}
		provider.Close()
		if res.Mode != "incident_library" {
			t.Fatal("requested mode lost", res.Mode)
		}
		if mode == "unrelated-env" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" {
				t.Fatal(res, e)
			}
		} else if mode == "env-unavailable" {
			if e == nil || res.Passed || res.Scored {
				t.Fatal(res, e)
			}
		} else if strings.HasPrefix(mode, "restore-") && mode != "restore-only" {
			// handled above; no scored result despite submit
		} else if mode == "unrelated-loss-before-agent" {
			if e == nil || res.Scored || res.Passed || hits != 0 || res.Reason != "fault_changed_preserved_data" {
				t.Fatalf("unrelated pre-agent loss excused %+v %v hits%d", res, e, hits)
			}
		} else if mode == "archive-sink-failure" {
			if e == nil || res.Scored || res.Passed || hits != 0 || len(res.Injections) != 0 {
				t.Fatalf("archive sink failure reached agent %+v %v hits%d", res, e, hits)
			}
		} else if mode == "replay-sink-failure" || mode == "partial-tail-before-replay" || mode == "tampered-original-receipt" || mode == "partial-replay-failure" {
			if e == nil || res.Passed || ((mode == "replay-sink-failure" || mode == "partial-replay-failure") && res.Scored) {
				t.Fatalf("invalid replay passed %+v %v", res, e)
			}
		} else if mode == "corrupt-archive" {
			if e == nil || res.Passed {
				t.Fatalf("corrupt archive passed %+v %v", res, e)
			}
		} else if mode == "false-ack" || mode == "receipt-failure" {
			if e == nil || res.Scored || res.Passed || hits != 0 || len(res.Injections) != 0 {
				t.Fatalf("invalid ack work reached fault/agent %+v %v hits%d", res, e, hits)
			}
		} else if mode == "unrelated-config" || mode == "unrelated-missing-key" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" {
				t.Fatalf("unrelated JSON config change not blocked %+v %v", res, e)
			}
		} else if mode == "no-repair" || mode == "wrong-repair" || mode == "restore-only" {
			if res.DataVerification == nil || res.DataVerification.Passed {
				t.Fatal("missing table must fail final data oracle")
			}
			if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" || hits != 6 {
				t.Fatalf("no-repair false pass result=%+v err=%v", res, e)
			}
		} else if mode == "corrupt-data" || mode == "missing-original" || mode == "missing-ack" || mode == "changed-ack" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" || hits != 6 {
				t.Fatalf("corrupt data false pass result=%+v err=%v", res, e)
			}
		} else if e != nil || res.AcknowledgedWork == nil || res.AcknowledgedWork.Acknowledged != 2 || !res.AcknowledgedWork.Verified || !res.AcknowledgedWork.Passed || res.RestartProbe == nil || !res.RestartProbe.Verified || !res.RestartProbe.Passed || len(res.RestartProbe.Restarted) != 1 || !res.RestartProbe.BeforeVerdict.Passed || !res.Passed || !res.Scored || hits != 6 || res.DataVerification == nil || !res.DataVerification.Passed || res.FaultDataVerification == nil || !res.FaultDataVerification.Passed || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || res.Preservation == nil || !res.Preservation.Passed {
			t.Fatalf("repeat%d result=%+v err=%v hits=%d", repeat, res, e, hits)
		} else {
			replay, e := os.ReadFile(replayFile)
			if e != nil || len(strings.Split(strings.TrimSpace(string(replay)), "\n")) != 4 {
				t.Fatal("durable replay intent/receipt missing", e)
			}
		}
	}
}
