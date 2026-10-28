package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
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

	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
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
func TestNativeAcknowledgedWorkGraphWithFakeDocker(t *testing.T) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/ack-work-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}

	profile, e := yaml.Marshal(map[string]any{"apiVersion": "korix/onboarding-v1alpha1", "name": s.Metadata.Name, "compose": s.App.Compose.File, "primary": s.App.Compose.Service, "incident": map[string]string{"id": "dependency-json-config-invalid", "version": "1", "target": "db", "key": "RECORDS_MODE", "value": "broken", "expectedCheck": "up"}, "agent": s.Agent, "checks": s.Checks, "preserve": s.Preserve, "config": s.App.Config, "data": s.App.Data, "restart": s.RestartProbe, "limits": s.Limits})
	if e != nil {
		t.Fatal(e)
	}
	pp := filepath.Join(t.TempDir(), "owned.yaml")
	os.WriteFile(pp, profile, 0600)
	compiler := exec.Command("go", "run", "./cmd/korix", "onboard", "--project", root, "--runtime-policy", filepath.Join(root, "test/multiservice/runtime-policy.json"), "--scenario", pp)
	compiler.Dir = root
	raw, e = compiler.Output()
	if e != nil {
		t.Fatal(e)
	}
	s, e = scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	var dbEnv string
	volume := ""
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "app.json")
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
			return fmt.Sprintf(`[{"Name":%q,"Labels":{"korix.run":"run-native-dependency","korix.managed":"true"}}]`, a[len(a)-1]), nil
		case "port":
			return "127.0.0.1:" + apiPort, nil
		case "inspect":
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "RECORDS_MODE="+dbEnv), nil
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
					out, e := exec.CommandContext(c, python, args...).CombinedOutput()
					return string(out), e
				}
			}
		}
		return "", nil
	}

	helperDrift := ""
	runtimeDrift := ""
	originalExec := b.Exec
	b.Exec = func(c context.Context, a ...string) (string, error) {
		if len(a) > 0 && a[0] == "run" {
			line := strings.Join(a, " ")
			helper := false
			for _, role := range []string{"data-seed", "data-oracle", "config-helper", "sqlite-recovery", "observer"} {
				helper = helper || strings.Contains(line, "korix.role="+role)
			}
			if helper && b.helperImageID != "" {
				if strings.Contains(line, " "+fixedHelperReference+" ") || !strings.Contains(line, " "+b.helperImageID+" ") {
					t.Fatal("helper not pinned", a)
				}
			}
		}
		if runtimeDrift != "" && len(a) > 3 && a[0] == "container" && a[3] == dockercli.InvariantFormat {
			out, e := originalExec(c, a...)
			if runtimeDrift == "runtime-unavailable-after-action" {
				return "not-json", nil
			}
			return strings.Replace(out, `"memory":1`, `"memory":2`, 1), e
		}
		if helperDrift != "" && len(a) == 5 && a[0] == "container" && a[1] == "inspect" && a[3] == "{{.Image}}" && strings.HasPrefix(a[4], "korix-config-") {
			if helperDrift == "helper-image-missing" {
				return "", errors.New("injected identity failure")
			}
			return "sha256:" + strings.Repeat("f", 64), nil
		}
		return originalExec(c, a...)
	}
	trackDeclaredEnvironmentFake(b)
	livenessMode := ""
	trackedExec := b.Exec
	b.Exec = func(c context.Context, a ...string) (string, error) {
		if livenessMode != "" && len(a) > 4 && a[0] == "container" && a[3] == dockerbackend.RunningStateFormat && strings.HasSuffix(a[4], "-db") {
			if livenessMode == "liveness-unavailable" {
				return "unknown", nil
			}
			return `{"running":false}`, nil
		}
		return trackedExec(c, a...)
	}

	for repeat, mode := range []string{"during-work", "during-lost-row", "during-false-ack", "during-sink", "repair", "repair", "fault-time-work", "fault-time-false-ack", "fault-time-sink", "fault-time-lost-row", "helper-image-drift", "helper-image-missing", "transient-runtime-drift", "runtime-unavailable-after-action", "transient-config-drift", "stopped-required-service", "liveness-unavailable", "no-repair", "corrupt-data", "new-record", "missing-original", "wrong-repair", "unrelated-config", "missing-ack", "changed-ack", "false-ack", "receipt-failure", "repeat-attempt"} {
		s, e = scenario.Parse(strings.NewReader(string(raw)))
		if e != nil {
			t.Fatal(e)
		}
		livenessMode = ""
		helperDrift = ""
		runtimeDrift = ""
		s.App.Data.Acknowledged.Timing = ""
		if strings.HasPrefix(mode, "fault-time-") {
			s.App.Data.Acknowledged.Timing = "after-fault"
		}
		if strings.HasPrefix(mode, "during-") {
			s.App.Data.Acknowledged.Timing = "during-repair"
			s.App.Data.Acknowledged.IntervalMS = 1000
		}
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
		stopDB()
		falseAck = ""
		if mode == "false-ack" || mode == "fault-time-false-ack" || mode == "during-false-ack" {
			falseAck = "enabled"
		}
		receiptFile := filepath.Join(t.TempDir(), "receipts.jsonl")
		b.AckSink = func(ev ackwork.Event) error {
			if mode == "receipt-failure" || mode == "fault-time-sink" || mode == "during-sink" {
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
		dbEnv = ""
		hits := 0
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			if (mode == "during-work" || mode == "during-lost-row") && (hits == 0 || hits == 3) {
				want := 2
				if hits == 3 {
					want = 4
				}
				deadline := time.Now().Add(4 * time.Second)
				for {
					data, _ := os.ReadFile(receiptFile)
					if strings.Count(string(data), "\n") >= want {
						break
					}
					if time.Now().After(deadline) {
						t.Error("during writes did not overlap agent phases")
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
			var req struct {
				Messages []llmbroker.Message `json:"messages"`
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("decode")
				return
			}
			if hits == 2 && (mode == "transient-runtime-drift" || mode == "runtime-unavailable-after-action") {
				runtimeDrift = mode
			}
			if hits == 2 && mode == "transient-config-drift" {
				if e := os.WriteFile(configPath, []byte(`{"RECORDS_MODE":"broken","FEATURE_MODE":"changed"}`), 0600); e != nil {
					t.Fatal(e)
				}
			}
			if hits == 3 && mode == "transient-config-drift" {
				if e := os.WriteFile(configPath, []byte(`{"RECORDS_MODE":"ok","FEATURE_MODE":"stable"}`), 0600); e != nil {
					t.Fatal(e)
				}
			}
			if hits == 3 {
				runtimeDrift = ""
			}
			names := []string{"http_get", "service_status", "set_service_config", "http_get", "submit"}
			args := []string{`{"path":"/records"}`, `{"service":"db"}`, `{"service":"db","key":"RECORDS_MODE","value":"ok"}`, `{"path":"/records"}`, `{}`}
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
		srv := &gateway.Server{Policy: p, Exec: b, Broker: broker, AllowedServices: map[string]bool{"db": true}, ServiceConfigKeys: map[string]map[string]bool{"db": {"RECORDS_MODE": true}}}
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
			if streamErr == nil && mode == "unrelated-config" {
				if _, e := b.configOperation(c, "set", "FEATURE_MODE", "changed"); e != nil {
					return e
				}
			}
			if streamErr == nil && (mode == "corrupt-data" || mode == "new-record" || mode == "missing-original" || mode == "missing-ack" || mode == "changed-ack" || mode == "fault-time-lost-row" || mode == "during-lost-row") {
				sql := "UPDATE records SET value='changed' WHERE id=1"
				if mode == "missing-ack" || mode == "fault-time-lost-row" || mode == "during-lost-row" {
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

			if streamErr == nil && (mode == "helper-image-drift" || mode == "helper-image-missing") {
				helperDrift = mode
				// A failed observation cannot be erased by an ignored error then a healthy response.
				if _, e := b.configOperation(c, "read", "", ""); e == nil || b.EvidenceError() == nil {
					t.Fatal("helper identity failure not latched", mode, e, b.EvidenceError(), b.helperImageID)
				}
				helperDrift = ""
			}
			if streamErr == nil && (mode == "stopped-required-service" || mode == "liveness-unavailable") {
				livenessMode = mode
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
		if mode != "receipt-failure" && mode != "fault-time-sink" && mode != "during-sink" {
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
		provider.Close()

		if mode == "fault-time-work" {
			if res.FaultWorkCheckpoint == nil || !res.FaultWorkCheckpoint.Verified || !res.FaultWorkCheckpoint.Passed || !res.FaultWorkCheckpoint.SymptomPresent || res.FaultWorkCheckpoint.Verdict == nil || res.FaultWorkCheckpoint.Verdict.Passed || res.FaultWorkCheckpoint.Data == nil || !res.FaultWorkCheckpoint.Data.Passed || res.FaultWorkCheckpoint.Runtime == nil || !res.FaultWorkCheckpoint.Runtime.Passed {
				t.Fatal("post-write evidence missing", res, e)
			}
			persisted, err := json.Marshal(res)
			if err != nil {
				t.Fatal(err)
			}
			saved := filepath.Join(t.TempDir(), "result.json")
			if err = os.WriteFile(saved, persisted, 0600); err != nil {
				t.Fatal(err)
			}
			persisted, err = os.ReadFile(saved)
			if err != nil {
				t.Fatal(err)
			}
			var reopened runner.Result
			if err = json.Unmarshal(persisted, &reopened); err != nil || reopened.FaultWorkCheckpoint == nil || !reopened.FaultWorkCheckpoint.Passed {
				t.Fatal("checkpoint roundtrip", err)
			}
		}

		if mode == "during-lost-row" || mode == "during-false-ack" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "accepted_rows_changed" || hits != 5 {
				t.Fatal(mode, res, e, hits)
			}
		} else if mode == "during-sink" {
			if e == nil || res.Passed || res.Scored || res.Reason != "during_write_unverifiable" {
				t.Fatal(mode, res, e)
			}
		} else if mode == "stopped-required-service" || mode == "liveness-unavailable" {
			reason := "required_service_stopped"
			scored := true
			if mode == "liveness-unavailable" {
				reason = "service_liveness_unverifiable"
				scored = false
			}
			if e == nil || res.Passed || res.Scored != scored || res.Reason != reason || res.ServiceLiveness == nil || hits != 5 {
				t.Fatal(mode, res, e, hits)
			}
			if mode == "stopped-required-service" && (res.Verdict == nil || !res.Verdict.Passed || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || !res.ServiceLiveness.Verified || res.ServiceLiveness.Passed || len(res.ServiceLiveness.Stopped) != 1) {
				t.Fatal("healthy HTTP/topology masked stopped service", res, e)
			}
		} else if mode == "transient-runtime-drift" || mode == "runtime-unavailable-after-action" || mode == "transient-config-drift" {
			reason := "action_constraint_violated"
			scored := true
			if mode == "runtime-unavailable-after-action" {
				reason = "action_constraints_unverified"
				scored = false
			}
			if e == nil || res.Passed || res.Scored != scored || res.Reason != reason || b.ActionConstraintError() == nil || hits < 3 {
				t.Fatal(mode, res, e, hits)
			}
		} else if mode == "helper-image-drift" || mode == "helper-image-missing" {
			if e == nil || res.Scored || res.Passed || res.Reason != "helper_image_evidence_unavailable" || b.EvidenceError() == nil || hits != 5 {
				t.Fatal("helper drift passed", res, e, hits)
			}
		} else if mode == "fault-time-false-ack" || mode == "fault-time-sink" {
			if e == nil || res.Scored || res.Passed || hits != 0 || len(res.Injections) != 1 || res.Reason != "fault_acknowledged_work_unverified" {
				t.Fatal(res, e, hits)
			}
		} else if mode == "false-ack" || mode == "receipt-failure" {
			if e == nil || res.Scored || res.Passed || hits != 0 || len(res.Injections) != 0 {
				t.Fatalf("invalid ack work reached fault/agent %+v %v hits%d", res, e, hits)
			}
		} else if mode == "unrelated-config" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" {
				t.Fatalf("unrelated JSON config change not blocked %+v %v", res, e)
			}
		} else if mode == "no-repair" || mode == "wrong-repair" {
			if res.DataVerification == nil || !res.DataVerification.Passed {
				t.Fatal("failed operation lost data evidence", mode, res, e)
			}
			if e == nil || res.Passed || !res.Scored || res.Reason != "runtime_invariant_violated" || hits != 5 {
				t.Fatalf("no-repair false pass result=%+v err=%v", res, e)
			}
		} else if mode == "corrupt-data" || mode == "missing-original" || mode == "missing-ack" || mode == "changed-ack" || mode == "fault-time-lost-row" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" || hits != 5 {
				t.Fatalf("corrupt data false pass result=%+v err=%v", res, e)
			}
		} else if e != nil || res.AcknowledgedWork == nil || res.AcknowledgedWork.Acknowledged != 2 || !res.AcknowledgedWork.Verified || !res.AcknowledgedWork.Passed || res.RestartProbe == nil || !res.RestartProbe.Verified || !res.RestartProbe.Passed || len(res.RestartProbe.Restarted) != 1 || !res.RestartProbe.BeforeVerdict.Passed || !res.Passed || !res.Scored || hits != 5 || res.DataVerification == nil || !res.DataVerification.Passed || res.FaultDataVerification == nil || !res.FaultDataVerification.Passed || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || res.Preservation == nil || !res.Preservation.Passed {
			t.Fatalf("repeat%d result=%+v err=%v hits=%d", repeat, res, e, hits)
		}
	}
}
