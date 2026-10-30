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

	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/pglock"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
)

// Actual PostgreSQL server + Python HTTP app + Python/LangGraph agent and direct oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativePostgresGraphWithFakeDocker(t *testing.T)             { nativePostgresGraph(t, false) }
func TestNativePostgresSourceRepairGraphWithFakeDocker(t *testing.T) { nativePostgresGraph(t, true) }
func TestNativePostgresAcknowledgedGraphWithFakeDocker(t *testing.T) {
	nativePostgresGraphACK(t, true, true)
}
func nativePostgresGraph(t *testing.T, source bool) { nativePostgresGraphACK(t, source, false) }
func nativePostgresGraphACK(t *testing.T, source, ack bool) {
	nativePostgresGraphAll(t, source, ack, false)
}
func TestNativePostgresLockGraphWithFakeDocker(t *testing.T) {
	nativePostgresGraphAll(t, false, false, true)
}
func TestNativePostgresFreshWorkGraphWithFakeDocker(t *testing.T) {
	nativePostgresGraphProfile(t, true, true, false, true)
}
func nativePostgresGraphAll(t *testing.T, source, ack, lock bool) {
	nativePostgresGraphProfile(t, source, ack, lock, false)
}
func TestNativePostgresContinuityGraphWithFakeDocker(t *testing.T) {
	nativePostgresGraphContinuity(t, true, true, false, true, true)
}
func TestNativePostgresLockContinuityGraphWithFakeDocker(t *testing.T) {
	nativePostgresGraphContinuity(t, false, true, true, true, true)
}
func nativePostgresGraphProfile(t *testing.T, source, ack, lock, fresh bool) {
	nativePostgresGraphContinuity(t, source, ack, lock, fresh, false)
}
func nativePostgresGraphContinuity(t *testing.T, source, ack, lock, fresh, continuity bool) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	repo := root
	root = t.TempDir()
	for _, p := range []string{"test/multiservice/postgres-scenario.yaml", "test/multiservice/postgres-compose.yaml", "test/multiservice/postgres-seed.json", "test/multiservice/postgres-api/Dockerfile", "test/multiservice/postgres-api/app.py", "test/multiservice/runtime-policy.json", "test/agent-llm/agent/Dockerfile", "test/agent-llm/agent/agent.py"} {
		b, e := os.ReadFile(filepath.Join(repo, p))
		if e != nil {
			t.Fatal(e)
		}
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0700)
		os.WriteFile(filepath.Join(root, p), b, 0600)
	}
	good, _ := os.ReadFile(filepath.Join(root, "test/multiservice/postgres-api/app.py"))
	bad := strings.Replace(string(good), "os.environ.get('RECORDS_MODE','ok')", "'broken'", 1)
	os.WriteFile(filepath.Join(root, "broken.py"), []byte(bad), 0600)
	ackReceipt := filepath.Join(t.TempDir(), "receipts.jsonl")
	falseAck := false
	writeBroken := false
	wrongWrite := false
	restartLoss := false
	restartLossID := 11
	candidate := ""
	images := map[string]string{}
	apiImage := "sha256:" + strings.Repeat("b", 64)
	buildSeq := 0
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
	lateReacquire := false
	postRepairReads := 0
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
		script := filepath.Join(root, "test/multiservice/postgres-api/app.py")
		if candidate != "" {
			script = candidate
		}
		apiProcess = exec.Command(python, script)
		apiProcess.Env = []string{"PATH=" + os.Getenv("PATH"), "TEST_BIND=127.0.0.1", "TEST_PORT=" + apiPort, "TEST_PSQL=" + filepath.Join(bin, "psql"), "DB_HOST=" + sock, "RECORDS_MODE=" + apiEnv, "PYTHONDONTWRITEBYTECODE=1", "ACK_WRITES=enabled"}
		if writeBroken {
			apiProcess.Env = append(apiProcess.Env, "TEST_WRITE_BROKEN=enabled")
		}
		if wrongWrite {
			apiProcess.Env = append(apiProcess.Env, "TEST_WRONG_WRITE=enabled")
		}
		if falseAck {
			apiProcess.Env = append(apiProcess.Env, "TEST_FALSE_ACK=enabled")
		}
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
		case "build":
			buildSeq++
			image := fmt.Sprintf("sha256:%064x", buildSeq+100)
			for i, v := range a {
				if v == "-t" {
					images[a[i+1]] = image
				}
			}
			if strings.HasSuffix(a[len(a)-1], "candidate") {
				candidate = filepath.Join(a[len(a)-1], "app.py")
			}
		case "rm":
			if strings.HasSuffix(a[len(a)-1], "-api") {
				stopAPI()
			}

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
				image := "sha256:" + strings.Repeat("b", 64)
				if a[len(a)-1] == "korix-app-run-native-dependency-api" {
					image = apiImage
				}
				return `{"image":"` + image + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			if a[0] == "image" && images[a[len(a)-1]] != "" {
				return images[a[len(a)-1]], nil
			}
			if a[0] == "container" && a[len(a)-1] == "korix-app-run-native-dependency-api" {
				return apiImage, nil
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
			if a[1] == "-d" && lock {
				cmd := exec.Command(filepath.Join(bin, "psql"), "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", sock, "-U", "postgres", "-d", "postgres", "-c", a[len(a)-1])
				if e := cmd.Start(); e != nil {
					return "", e
				}
				go cmd.Wait()
				return "", nil
			}
			if a[1] == "korix-app-run-native-dependency-db" {
				if len(a) != 16 || a[2] != "psql" || a[10] != "-U" || a[11] != "postgres" || a[14] != "-c" {
					return "", fmt.Errorf("unbound PG command %v", a)
				}
				if unavailable {
					return "", fmt.Errorf("direct DB unavailable")
				}
				if lateReacquire && strings.Contains(a[15], "json_build_object('table'") {
					postRepairReads++
					if postRepairReads == 4 {
						contract := pglock.Contract{Run: b.RunID, Table: "records"}
						sql, e := contract.HoldSQL(b.postgresPlan.Prepared)
						if e != nil {
							return "", e
						}
						cmd := exec.Command(filepath.Join(bin, "psql"), "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", sock, "-U", "postgres", "-d", "postgres", "-c", sql)
						if e = cmd.Start(); e != nil {
							return "", e
						}
						go cmd.Wait()
						for i := 0; i < 100; i++ {
							if _, e = contract.Inspect(c, b.postgresPlan.Prepared, sqlExec); e == nil {
								break
							}
							time.Sleep(10 * time.Millisecond)
						}
					}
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
			if restartLoss && b.AckReport != nil {
				if _, e := sqlExec(c, fmt.Sprintf("DELETE FROM records WHERE id=%d", restartLossID)); e != nil {
					return "", e
				}
			}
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
				image := a[len(a)-1]
				if images[image] != "" {
					apiImage = images[image]
				}
				if strings.HasPrefix(image, "sha256:") {
					apiImage = image
				}
				startAPI()
			}

		}
		return "", nil
	}
	trackDeclaredEnvironmentFake(b)
	modes := []string{"repair", "repair", "no-repair", "corrupt-data", "new-record", "missing-original", "server-settings", "wrong-mount", "wrong-cluster", "oracle-unavailable"}
	if source {
		modes = []string{"repair", "wrong-source", "no-rebuild", "corrupt-data", "stable", "candidate-extra"}
	}
	if ack {
		modes = []string{"repair", "lost-accepted", "false-ack", "during-repair"}
	}
	if lock {
		modes = []string{"repair", "no-repair", "wrong-target", "corrupt-data", "wrong-mount", "lost-receipt", "reacquired", "late-lock"}
	}
	if fresh {
		modes = []string{"repair", "write-broken", "false-ack", "wrong-write", "lost-receipt", "lost-fresh-confirmation", "restart-loss", "precreated-false-ack"}
	}
	if continuity {
		modes = []string{"repair", "lost-original-ack", "fresh-write-broken", "fresh-false-ack", "lost-fresh-confirmation", "lost-fresh-receipt", "restart-old-loss", "restart-fresh-loss"}
	}
	if lock && continuity {
		modes = append(modes, "no-repair", "wrong-target", "lost-receipt", "unaffected-loss")
	}
	for repeat, mode := range modes {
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
		if source {
			candidate = ""
			apiImage = "sha256:" + strings.Repeat("b", 64)
			cfg := sourcerepair.Config{Service: "api", Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}
			s.App.Source = &cfg
			s.Faults = []scenario.Fault{{ID: "source-bad", Type: scenario.FaultSourceOverlay, Target: "api", Params: map[string]string{"file": "app.py", "patch": "broken.py"}, Expect: []string{"up"}}}
			s.Agent.Tools = []string{"http_get", "read_source", "write_source", "rebuild_app", "llm", "submit"}
			s.Agent.MaxSteps = 40
			plan, e := sourcerepair.Prepare(filepath.Join(root, "test/multiservice/postgres-api"), cfg)
			if e != nil {
				t.Fatal(e)
			}
			if e = b.ConfigureSource(plan, filepath.Join(t.TempDir(), "candidate"), func(sourcerepair.Event) error { return nil }); e != nil {
				t.Fatal(e)
			}
			if mode == "stable" {
				s.Stability = &scenario.Stability{Samples: 2, Interval: scenario.Duration{Duration: time.Second}}
			}
		}
		if ack {
			cpath := filepath.Join(root, "test/multiservice/postgres-compose.yaml")
			text, _ := os.ReadFile(filepath.Join(repo, "test/multiservice/postgres-compose.yaml"))
			text = []byte(strings.Replace(string(text), "DB_HOST: db, RECORDS_MODE: ok", "DB_HOST: db, RECORDS_MODE: ok, ACK_WRITES: enabled", 1))
			os.WriteFile(cpath, text, 0600)
			b.FreshWriteSink = func(ev ackwork.Event) error {
				if continuity && mode == "lost-fresh-receipt" && ev.State == "acknowledged" {
					return fmt.Errorf("fresh receipt lost")
				}
				return nil
			}
			b.FreshSink = func(ackwork.Event) error {
				if fresh && mode == "lost-fresh-confirmation" {
					return fmt.Errorf("fresh confirmation lost")
				}
				return nil
			}
			b.AckSink = func(ev ackwork.Event) error {
				f, e := os.OpenFile(ackReceipt, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
				if e != nil {
					return e
				}
				defer f.Close()
				if fresh && !lock && mode == "lost-receipt" && ev.State == "acknowledged" {
					return fmt.Errorf("receipt lost")
				}
				if e = json.NewEncoder(f).Encode(ev); e != nil {
					return e
				}
				return f.Sync()
			}
			os.Remove(ackReceipt)
			fixture := strings.Replace(string(mustReadPG(t, filepath.Join(repo, "test/multiservice/ack-work.json"))), "korix/sqlite-fixture-v1alpha1", "korix/postgres-fixture-v1alpha1", 1)
			os.WriteFile(filepath.Join(root, "ack-pg.json"), []byte(fixture), 0600)
			s.App.Data.Postgres.VerificationPolicy = "preserve-original"
			s.App.Data.Acknowledged = &ackwork.Config{Fixture: "ack-pg.json", Path: "/synthetic-write", Timing: "after-fault"}
			if mode == "during-repair" {
				s.App.Data.Acknowledged.Timing = "during-repair"
				s.App.Data.Acknowledged.IntervalMS = 1000
			}
			for i := range s.Checks {
				if s.Checks[i].ID == "declared-data" {
					s.Checks[i].JSONEquals = ""
					s.Checks[i].Body = "declared-second-record"
				}
			}
			falseAck = mode == "false-ack" || mode == "precreated-false-ack"
			writeBroken = fresh && mode == "write-broken"
			wrongWrite = fresh && mode == "wrong-write"
			restartLoss = fresh && (mode == "restart-loss" || mode == "restart-old-loss" || mode == "restart-fresh-loss")
			restartLossID = 11
			if mode == "restart-fresh-loss" {
				restartLossID = 21
			}
			if fresh {
				s.App.Data.Acknowledged.Timing = "after-repair"
				s.App.Data.Acknowledged.ReadPath = "/records"
				if continuity {
					original := *s.App.Data.Acknowledged
					original.Timing = "after-fault"
					original.ReadPath = ""
					s.App.Data.Acknowledged = &original
					freshConfig := original
					freshConfig.Timing = "after-repair"
					freshConfig.ReadPath = "/records"
					freshConfig.Fixture = "fresh-pg.json"
					freshBytes, _ := os.ReadFile(filepath.Join(root, "ack-pg.json"))
					freshBytes = []byte(strings.ReplaceAll(string(freshBytes), "11,", "21,"))
					freshBytes = []byte(strings.ReplaceAll(string(freshBytes), "12,", "22,"))
					os.WriteFile(filepath.Join(root, "fresh-pg.json"), freshBytes, 0600)
					s.App.Data.Fresh = &freshConfig
				}
			}
		}
		if lock {
			s.App.Source = nil
			if continuity {
				s.App.Data.Acknowledged.Timing = ""
			} else {
				s.App.Data.Acknowledged = nil
			}
			seed, _ := os.ReadFile(filepath.Join(repo, "test/multiservice/postgres-seed.json"))
			var f map[string]any
			json.Unmarshal(seed, &f)
			tables := f["tables"].([]any)
			other := map[string]any{}
			original, _ := json.Marshal(tables[0])
			json.Unmarshal(original, &other)
			other["name"] = "unaffected"
			f["tables"] = append(tables, other)
			seed, _ = json.Marshal(f)
			os.WriteFile(filepath.Join(root, "test/multiservice/postgres-seed.json"), seed, 0600)
			s.Faults = []scenario.Fault{{ID: "db-lock", Type: scenario.FaultPostgresLock, Target: "db", Params: map[string]string{"table": "records"}, Expect: []string{"up"}}}
			s.Agent.Tools = []string{"postgres_lock_status", "release_postgres_lock", "http_get", "llm", "submit"}
			s.Agent.AllowedServices = []string{"db"}
			s.Limits.Agent.Duration = 90 * time.Second
			s.Limits.Grade.Duration = 30 * time.Second
			s.Stability = &scenario.Stability{Samples: 5, Interval: scenario.Duration{Duration: 2 * time.Second}}
			b.LockSink = func(ev pglock.Event) error {
				if mode == "lost-receipt" && ev.State == "release_confirmed" {
					return fmt.Errorf("disk unavailable")
				}
				return nil
			}
		}
		apiEnv = ""
		mountWrong = false
		identityWrong = false
		unavailable = false
		lateReacquire = false
		postRepairReads = 0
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
			if source {
				content := string(good)
				if mode == "wrong-source" {
					content = bad
				}
				enc, _ := json.Marshal(map[string]string{"path": "app.py", "content": content})
				names = []string{"http_get", "read_source", "write_source", "rebuild_app", "submit"}
				args = []string{`{"path":"/records"}`, `{"path":"app.py"}`, string(enc), `{}`, `{}`}
				if mode == "no-rebuild" {
					names[3] = "read_source"
					args[3] = `{"path":"app.py"}`
				}
			}
			if lock {
				names = []string{"postgres_lock_status", "release_postgres_lock", "http_get", "http_get", "submit"}
				args = []string{`{"service":"db"}`, `{"service":"db"}`, `{"path":"/records"}`, `{"path":"/records"}`, `{}`}
				if mode == "no-repair" || mode == "wrong-target" {
					names[1] = "postgres_lock_status"
					if mode == "wrong-target" {
						names[1] = "release_postgres_lock"
						args[1] = `{"service":"api"}`
					}
				}
			}
			if !lock && mode == "no-repair" {
				names[2] = "http_get"
				args[2] = `{"path":"/records"}`
			}
			if ack && mode == "during-repair" && (hits == 0 || hits == 4) {
				want := 2
				if hits == 4 {
					want = 4
				}
				deadline := time.Now().Add(4 * time.Second)
				for {
					r, _ := os.ReadFile(ackReceipt)
					if strings.Count(string(r), "\n") >= want {
						break
					}
					if time.Now().After(deadline) {
						t.Error("writes did not span repair")
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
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
		broker, e := llmbroker.New(llmbroker.Config{Endpoint: provider.URL, Model: "scripted", KeyEnv: "KORIX_SYNTHETIC_TEST_KEY", AllowLoopbackHTTP: true, MaxTokens: 2048, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, ToolNames: s.Agent.Tools})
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
			if fresh && streamErr == nil && mode == "precreated-false-ack" {
				for _, table := range b.ackPlan.Prepared.Fixture.Tables {
					for _, row := range table.Rows {
						var id int
						var value string
						json.Unmarshal(row[0], &id)
						json.Unmarshal(row[1], &value)
						if _, e := sqlExec(c, fmt.Sprintf("INSERT INTO records VALUES(%d,'%s')", id, strings.ReplaceAll(value, "'", "''"))); e != nil {
							return e
						}
					}
				}
			}
			if continuity && streamErr == nil {
				if mode == "unaffected-loss" {
					if _, e := sqlExec(c, "DELETE FROM unaffected WHERE id=1"); e != nil {
						return e
					}
				}
				if mode == "fresh-write-broken" {
					writeBroken = true
					startAPI()
				}
				if mode == "fresh-false-ack" {
					falseAck = true
					startAPI()
				}
				if mode == "lost-original-ack" {
					if _, e := sqlExec(c, "DELETE FROM records WHERE id=11"); e != nil {
						return e
					}
				}
			}
			if streamErr == nil && mode == "lost-accepted" {
				if _, e := sqlExec(c, "DELETE FROM records WHERE id=11;"); e != nil {
					return e
				}
			}
			if lock && streamErr == nil && mode == "reacquired" {
				contract := pglock.Contract{Run: b.RunID, Table: "records"}
				sql, e := contract.HoldSQL(b.postgresPlan.Prepared)
				if e != nil {
					return e
				}
				if _, e = b.Exec(c, "exec", "-d", "korix-app-"+b.RunID+"-db", "psql", "-c", sql); e != nil {
					return e
				}
				for i := 0; i < 100; i++ {
					if _, e = contract.Inspect(c, b.postgresPlan.Prepared, sqlExec); e == nil {
						break
					}
					time.Sleep(10 * time.Millisecond)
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
			if streamErr == nil && mode == "candidate-extra" {
				if e := os.WriteFile(filepath.Join(filepath.Dir(candidate), "extra.py"), []byte("extra"), 0600); e != nil {
					return e
				}
			}
			if streamErr == nil {
				lateReacquire = lock && mode == "late-lock"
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
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		res, e := runner.Run(ctx, s, b, agent, l)
		cancel()
		l.Close()
		provider.Close()
		if continuity {
			if mode == "repair" {
				if e != nil || !res.Passed || res.FreshWork == nil || !res.FreshWork.Passed || res.AcknowledgedWork == nil || !res.AcknowledgedWork.Passed || !res.RestartProbe.Passed || lock && (res.FaultDataVerification == nil || res.FaultDataVerification.FaultScope == nil || !res.FaultDataVerification.FaultScope.Passed || res.Stability == nil || !res.Stability.Passed) {
					t.Fatalf("continuity %+v %v", res, e)
				}
			} else if mode == "lost-fresh-confirmation" || mode == "lost-fresh-receipt" || mode == "lost-receipt" {
				if e == nil || res.Passed || res.Scored {
					t.Fatalf("uncertain continuity %+v %v", res, e)
				}
			} else if e == nil || res.Passed || !res.Scored {
				t.Fatalf("continuity negative %s %+v %v", mode, res, e)
			}
			continue
		}
		if fresh {
			if mode == "repair" {
				if e != nil || !res.Passed || !res.Scored || res.FreshWork == nil || !res.FreshWork.Passed || res.RestartProbe == nil || !res.RestartProbe.Passed || lock && (res.FaultDataVerification == nil || res.FaultDataVerification.FaultScope == nil || !res.FaultDataVerification.FaultScope.Passed || res.Stability == nil || !res.Stability.Passed) {
					t.Fatalf("fresh pass %+v %v", res, e)
				}
			} else if mode == "wrong-write" || mode == "restart-loss" || mode == "false-ack" || mode == "write-broken" || mode == "precreated-false-ack" {
				if e == nil || res.Passed || !res.Scored {
					t.Fatalf("fresh data negative %s %+v %v", mode, res, e)
				}
			} else if e == nil || res.Passed || res.Scored {
				t.Fatalf("fresh uncertain %s %+v %v", mode, res, e)
			}
			continue
		}
		if lock {
			if mode == "repair" || mode == "stable" {
				if e != nil || !res.Passed || !res.Scored || res.FaultDataVerification == nil || res.FaultDataVerification.Passed || res.FaultDataVerification.Verified || res.FaultDataVerification.FaultScope == nil || !res.FaultDataVerification.FaultScope.Passed || res.DataVerification == nil || !res.DataVerification.Passed || res.Stability == nil || !res.Stability.Passed {
					t.Fatalf("lock repair %+v %v", res, e)
				}
			} else if mode == "wrong-mount" || mode == "lost-receipt" || mode == "reacquired" || mode == "late-lock" {
				if e == nil || res.Passed || res.Scored {
					t.Fatalf("uncertain lock %+v %v", res, e)
				}
			} else if e == nil || res.Passed || !res.Scored {
				t.Fatalf("lock negative %s %+v %v", mode, res, e)
			}
			continue
		}
		if mode == "false-ack" {
			if e == nil || res.Passed || res.Scored || hits != 0 {
				t.Fatalf("false ACK accepted %+v %v", res, e)
			}
		} else if mode == "lost-accepted" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" {
				t.Fatalf("accepted loss passed %+v %v", res, e)
			}
		} else if mode == "candidate-extra" {
			if e == nil || res.Passed || res.Scored {
				t.Fatalf("extra candidate accepted %+v %v", res, e)
			}
		} else if mode == "wrong-source" || mode == "no-rebuild" {
			if e != nil || res.Passed || !res.Scored || res.Reason != "checks_failed" {
				t.Fatalf("source negative %+v %v", res, e)
			}
		} else if mode == "server-settings" || mode == "wrong-mount" || mode == "wrong-cluster" || mode == "oracle-unavailable" {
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
		} else if e != nil || !res.Passed || !res.Scored || hits != 5 || res.DataVerification == nil || !res.DataVerification.Passed || res.FaultDataVerification == nil || !res.FaultDataVerification.Passed || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || res.Preservation == nil || !res.Preservation.Passed || res.RestartProbe == nil || !res.RestartProbe.Passed || lock && (res.FaultDataVerification == nil || res.FaultDataVerification.FaultScope == nil || !res.FaultDataVerification.FaultScope.Passed || res.Stability == nil || !res.Stability.Passed) {
			t.Fatalf("repeat%d result=%+v err=%v hits=%d", repeat, res, e, hits)
		}
		if ack && (mode == "repair" || mode == "during-repair") {
			r, e := os.ReadFile(ackReceipt)
			if e != nil || strings.Count(string(r), `"state":"acknowledged"`) != 2 || res.AcknowledgedWork == nil || !res.AcknowledgedWork.Passed {
				t.Fatal("ACK evidence missing", string(r), res.AcknowledgedWork, e)
			}
		}
		if source && mode == "stable" && (res.Stability == nil || !res.Stability.Passed || res.Stability.Samples != 2) {
			t.Fatal("stability evidence absent", res.Stability)
		}
		if source && (mode == "repair" || mode == "stable") && (res.SourceRepair == nil || res.SourceRepair.Deployments != 2) {
			t.Fatal("source lifecycle missing", res.SourceRepair)
		}
	}
}

func mustReadPG(t *testing.T, p string) []byte {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
