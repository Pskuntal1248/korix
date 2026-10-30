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
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"go.yaml.in/yaml/v3"
)

// Actual Python API + Python or Node SQLite dependency + native Python agent
// + broker/gateway + graph runner + independent local SQLite oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativeSourceRepairGraphWithFakeDocker(t *testing.T)     { nativeSourceGraph(t, false) }
func TestNativeNodeSQLiteSourceGraphWithFakeDocker(t *testing.T) { nativeSourceGraph(t, true) }
func nativeSourceGraph(t *testing.T, nodeDB bool) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	node := ""
	if nodeDB {
		var e error
		node, e = exec.LookPath("node")
		if e != nil {
			t.Fatal("Node with node:sqlite required")
		}
		if out, e := exec.Command(node, "-e", `require('node:sqlite')`).CombinedOutput(); e != nil {
			t.Fatalf("node:sqlite unavailable: %s %v", out, e)
		}
	}
	repo := root
	root = t.TempDir()
	for _, p := range []string{"test/multiservice/cpu-quota-compose.yaml", "test/multiservice/cpu-quota-scenario.yaml", "test/multiservice/tcp-db/Dockerfile", "test/multiservice/tcp-db/app.py", "test/multiservice/tcp-api/Dockerfile", "test/multiservice/tcp-api/app.py", "test/multiservice/seed.json", "test/multiservice/ack-work.json", "test/multiservice/runtime-policy.json", "test/agent-llm/agent/Dockerfile", "test/agent-llm/agent/agent.py", "test/multiservice/node-sqlite/server.js", "test/multiservice/node-sqlite/Dockerfile"} {
		b, e := os.ReadFile(filepath.Join(repo, p))
		if e != nil {
			t.Fatal(e)
		}
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0700)
		os.WriteFile(filepath.Join(root, p), b, 0600)
	}
	sourcePath := "test/multiservice/tcp-db/app.py"
	sourceFile := "app.py"
	sourceContext := "test/multiservice/tcp-db"
	if nodeDB {
		sourcePath = "test/multiservice/node-sqlite/server.js"
		sourceFile = "server.js"
		sourceContext = "test/multiservice/node-sqlite"
		composePath := filepath.Join(root, "test/multiservice/cpu-quota-compose.yaml")
		b, e := os.ReadFile(composePath)
		if e != nil {
			t.Fatal(e)
		}
		os.WriteFile(composePath, []byte(strings.ReplaceAll(strings.Replace(string(b), "context: tcp-db", "context: node-sqlite", 1), "environment: {", "environment: {ACK_WRITES: \"enabled\", ")), 0600)
	}
	good, _ := os.ReadFile(filepath.Join(root, sourcePath))
	bad := strings.Replace(string(good), `mode = os.environ.get("RECORDS_MODE", "ok")`, `mode = "broken"`, 1)
	if nodeDB {
		bad = strings.Replace(string(good), "const mode = process.env.RECORDS_MODE || 'ok';", "const mode = 'broken';", 1)
	}
	os.WriteFile(filepath.Join(root, "broken.py"), []byte(bad), 0600)
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/cpu-quota-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}

	s.Agent.Task = "The application operation is failing. Investigate using available tools, repair the cause, then submit."
	s.Agent.Tools = []string{"http_get", "service_status", "read_source", "write_source", "rebuild_app", "llm", "submit"}
	s.RestartProbe = []string{"db"}
	if nodeDB {
		s.App.Data.Seed.VerificationPolicy = "preserve-original"
		s.App.Data.Acknowledged = &ackwork.Config{Path: "/synthetic-write", Fixture: "test/multiservice/ack-work.json", Timing: "after-fault"}
		for i := range s.Checks {
			if s.Checks[i].ID == "declared-data" {
				s.Checks[i].JSONEquals = ""
				s.Checks[i].Body = "declared-second-record"
			}
		}
	}
	cfg := &sourcerepair.Config{Service: "db", Inputs: []string{"Dockerfile", sourceFile}, Editable: []string{sourceFile}}
	profile, e := yaml.Marshal(map[string]any{"apiVersion": "korix/onboarding-v1alpha1", "name": "graph-source", "source": cfg, "compose": s.App.Compose.File, "primary": s.App.Compose.Service, "incident": scenario.Incident{ID: "source-behavior-regression", Version: "2", Target: "db", Key: sourceFile, Value: "broken.py", ExpectedCheck: "up"}, "agent": s.Agent, "checks": s.Checks, "preserve": s.Preserve, "data": s.App.Data, "restart": s.RestartProbe, "limits": s.Limits})
	if e != nil {
		t.Fatal(e)
	}
	pp := filepath.Join(t.TempDir(), "owned.yaml")
	if e = os.WriteFile(pp, profile, 0600); e != nil {
		t.Fatal(e)
	}
	compile := exec.Command("go", "run", "./cmd/korix", "onboard", "--project", root, "--runtime-policy", filepath.Join(root, "test/multiservice/runtime-policy.json"), "--scenario", pp)
	compile.Dir = repo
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
		path := script
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		appRuntime := python
		if nodeDB && strings.HasSuffix(path, ".js") {
			appRuntime = node
		}
		cmd := exec.Command(appRuntime, path)
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, append([]string{"TEST_BIND=127.0.0.1", "TEST_PORT=" + port, "PYTHONDONTWRITEBYTECODE=1", "ACK_WRITES=enabled"}, env...)...)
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
	apiProcess := startProcess("test/multiservice/tcp-api/app.py", apiPort, "DB_HOST=127.0.0.1", "DB_PORT="+dbPort)
	defer func() { apiProcess.Process.Kill(); apiProcess.Wait() }()
	b := NewOS("run-native-dependency", root, pol())
	sourceImages := map[string]string{}
	launchedImages := map[string]string{}
	sourceImage := "sha256:" + strings.Repeat("b", 64)
	candidateScript := ""
	buildSequence := 0
	otherRuntimeDrift := false
	falseAck := ""
	b.ResourceReader = nil
	b.Policy.TrustedLocalBuild = true
	b.Exec = func(c context.Context, a ...string) (string, error) {
		line := strings.Join(a, " ")
		switch a[0] {
		case "build":
			buildSequence++
			image := fmt.Sprintf("sha256:%064x", buildSequence+100)
			for i, v := range a {
				if v == "-t" {
					sourceImages[a[i+1]] = image
				}
			}
			if strings.HasSuffix(a[len(a)-1], "candidate") {
				candidateScript = filepath.Join(a[len(a)-1], sourceFile)
			}
		case "network":
			if a[1] == "inspect" {
				return `{"korix.run":"run-native-dependency","korix.managed":"true"}`, nil
			}

		case "container", "image":
			if a[1] != "inspect" {
				return "", nil
			}
			if a[3] == dockercli.InvariantFormat {
				extra := "\nnetwork \"korix-net-run-native-dependency\""

				n := int64(1000000000)
				if strings.HasSuffix(a[len(a)-1], "-db") {
					n = 1000000000
				}
				image := launchedImages[a[len(a)-1]]
				if image == "" {
					image = "sha256:" + strings.Repeat("b", 64)
				}
				if strings.HasSuffix(a[len(a)-1], "-db") {
					image = sourceImage
				}
				memory := "1"
				if otherRuntimeDrift && strings.HasSuffix(a[len(a)-1], "-api") {
					memory = "2"
				}
				return `{"image":"` + image + `","memory":` + memory + `,"nano_cpus":` + strconv.FormatInt(n, 10) + `,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}` + extra, nil
			}
			if a[0] == "image" {
				if id := sourceImages[a[len(a)-1]]; id != "" {
					return id, nil
				}
			}
			if a[0] == "container" && launchedImages[a[len(a)-1]] != "" {
				return launchedImages[a[len(a)-1]], nil
			}
			if a[0] == "container" && strings.HasSuffix(a[len(a)-1], "-db") {
				return sourceImage, nil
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
		case "restart", "start":
			if strings.HasSuffix(a[len(a)-1], "-db") {
				stopDB()
				script := sourcePath
				if candidateScript != "" {
					script = candidateScript
				}
				dbProcess = startProcess(script, dbPort, "TEST_DATABASE="+database, "RECORDS_MODE="+dbEnv, "TEST_FALSE_ACK="+falseAck)
			}
		case "run":
			for i, v := range a {
				if v == "--name" && i+1 < len(a) && strings.HasPrefix(a[i+1], "korix-app-") {
					launchedImages[a[i+1]] = a[len(a)-1]
				}
			}
			if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-db ") {
				for i, v := range a {
					if v == "-e" && strings.HasPrefix(a[i+1], "RECORDS_MODE=") {
						dbEnv = strings.TrimPrefix(a[i+1], "RECORDS_MODE=")

					}
				}

				stopDB()
				image := a[len(a)-1]
				if id := sourceImages[image]; id != "" {
					image = id
				}
				sourceImage = image
				script := sourcePath
				if candidateScript != "" {
					script = candidateScript
				}
				dbProcess = startProcess(script, dbPort, "TEST_DATABASE="+database, "RECORDS_MODE="+dbEnv, "TEST_FALSE_ACK="+falseAck)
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
	for repeat, mode := range []string{"repair", "wrong-repair", "no-rebuild", "corrupt-data", "other-runtime-drift", "evidence-failure", "stable", "stability-data", "stability-runtime", "stability-readiness", "lost-accepted-row", "false-ack", "during-source-repair", "candidate-extra-input"} {
		s, e = scenario.Parse(strings.NewReader(string(raw)))
		if e != nil {
			t.Fatal(e)
		}
		if mode == "stable" || strings.HasPrefix(mode, "stability-") {
			s.Stability = &scenario.Stability{Samples: 2, Interval: scenario.Duration{Duration: time.Second}}
		}
		if !nodeDB && (mode == "lost-accepted-row" || mode == "false-ack" || mode == "during-source-repair") {
			continue
		}
		receiptFile := filepath.Join(t.TempDir(), "receipts.jsonl")
		b.AckSink = func(ev ackwork.Event) error {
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
		falseAck = ""
		if mode == "false-ack" {
			falseAck = "enabled"
		}
		if mode == "during-source-repair" {
			s.App.Data.Acknowledged.Timing = "during-repair"
			s.App.Data.Acknowledged.IntervalMS = 1000
		}
		otherRuntimeDrift = false
		candidateScript = ""
		sourceImage = "sha256:" + strings.Repeat("b", 64)
		sourcePlan, e := sourcerepair.Prepare(filepath.Join(root, sourceContext), *cfg)
		if e != nil {
			t.Fatal(e)
		}
		if e = b.ConfigureSource(sourcePlan, filepath.Join(t.TempDir(), "candidate"), func(ev sourcerepair.Event) error {
			if mode == "evidence-failure" && ev.Stage == "repair_deployed" {
				return fmt.Errorf("evidence unavailable")
			}
			return nil
		}); e != nil {
			t.Fatal(e)
		}

		os.Remove(database)
		stopDB()
		dbEnv = ""
		hits := 0
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if mode == "during-source-repair" && (hits == 0 || hits == 4) {
				want := 2
				if hits == 4 {
					want = 4
				}
				deadline := time.Now().Add(4 * time.Second)
				for {
					body, _ := os.ReadFile(receiptFile)
					if strings.Count(string(body), "\n") >= want {
						break
					}
					if time.Now().After(deadline) {
						t.Error("accepted writes did not span source rebuild")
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

			names := []string{"http_get", "read_source", "write_source", "rebuild_app", "http_get", "submit"}
			content := string(good)
			if mode == "wrong-repair" {
				content = bad
			}
			encoded, _ := json.Marshal(map[string]string{"path": sourceFile, "content": content})
			args := []string{`{"path":"/records"}`, fmt.Sprintf(`{"path":%q}`, sourceFile), string(encoded), `{}`, `{"path":"/records"}`, `{}`}
			if mode == "no-rebuild" {
				names[3] = "service_status"
				args[3] = `{"service":"db"}`
			}

			if mode == "other-runtime-drift" && hits == 3 {
				otherRuntimeDrift = true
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
			if streamErr == nil && (mode == "corrupt-data" || mode == "lost-accepted-row") {
				sql := "UPDATE records SET value='changed' WHERE id=1"
				if mode == "lost-accepted-row" {
					sql = "DELETE FROM records WHERE id=11"
				}
				out, e := exec.CommandContext(c, python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute(sys.argv[2]);c.commit();c.close()`, database, sql).CombinedOutput()
				if e != nil {
					return fmt.Errorf("test mutation %s %w", out, e)
				}
			}
			if streamErr == nil && mode == "candidate-extra-input" {
				if e := os.WriteFile(filepath.Join(filepath.Dir(candidateScript), "unselected.js"), []byte("unexpected build input"), 0600); e != nil {
					return e
				}
			}
			return streamErr
		})
		l, e := ledger.Open(filepath.Join(t.TempDir(), "ledger.jsonl"), b.RunID)
		if e != nil {
			t.Fatal(e)
		}
		l.Observe(func(r ledger.Record) error {
			if r.Phase == "repair-stability-sample" && r.Sample == 1 {
				switch mode {
				case "stability-data":
					out, e := exec.CommandContext(context.Background(), python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute("UPDATE records SET value='late-change' WHERE id=1");c.commit();c.close()`, database).CombinedOutput()
					if e != nil {
						return fmt.Errorf("late synthetic data mutation %s %w", out, e)
					}
				case "stability-runtime":
					otherRuntimeDrift = true
				case "stability-readiness":
					stopDB()
				}
			}
			return nil
		})
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res, e := runner.Run(ctx, s, b, agent, l)
		cancel()
		l.Close()
		provider.Close()
		if mode == "candidate-extra-input" {
			if e == nil || res.Passed || res.Scored {
				t.Fatalf("candidate closure drift accepted %+v %v", res, e)
			}
		} else if mode == "false-ack" {
			if e == nil || res.Passed || res.Scored || res.Reason != "fault_acknowledged_work_unverified" || hits != 0 {
				t.Fatalf("false ack accepted %+v %v", res, e)
			}
		} else if mode == "lost-accepted-row" {
			if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" {
				t.Fatalf("accepted row lost %+v %v", res, e)
			}
		} else if mode == "repair" || mode == "stable" || mode == "during-source-repair" {
			if nodeDB {
				receipt, e := os.ReadFile(receiptFile)
				if e != nil || strings.Count(string(receipt), `"state":"acknowledged"`) != 2 {
					t.Fatalf("durable receipt evidence %s %v", receipt, e)
				}
			}
			if nodeDB && (res.AcknowledgedWork == nil || res.AcknowledgedWork.Acknowledged != 2 || !res.AcknowledgedWork.Verified || !res.AcknowledgedWork.Passed) {
				t.Fatalf("ACK evidence %+v", res.AcknowledgedWork)
			}
			if e != nil || !res.Passed || !res.Scored || res.DataVerification == nil || !res.DataVerification.Passed || res.RestartProbe == nil || !res.RestartProbe.Passed || res.SourceRepair == nil || res.SourceRepair.Deployments != 2 {
				t.Fatalf("repeat%d %+v %v", repeat, res, e)
			}
			if mode == "stable" && (res.Stability == nil || !res.Stability.Verified || !res.Stability.Passed || res.Stability.Samples != 2) {
				t.Fatal(res.Stability)
			}
		} else if strings.HasPrefix(mode, "stability-") {
			if e == nil || res.Passed || !res.Scored || res.Reason != "repair_not_stable" || res.Stability == nil || !res.Stability.Verified || res.Stability.Passed || res.Stability.Samples != 2 || res.RestartProbe == nil || !res.RestartProbe.Passed {
				t.Fatalf("late regression accepted %+v %v", res, e)
			}
		} else if mode == "evidence-failure" {
			if e == nil || res.Passed || res.SourceRepair == nil || !res.SourceRepair.EvidenceFailed {
				t.Fatalf("evidence failure accepted %+v %v", res, e)
			}
		} else if mode == "other-runtime-drift" {
			if e == nil || res.Passed || b.ActionConstraintError() == nil {
				t.Fatalf("unrelated runtime drift accepted %+v %v", res, e)
			}
		} else if res.Passed || !res.Scored || res.DataVerification == nil || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || (mode == "corrupt-data" && (e == nil || res.Reason != "seeded_data_changed")) || (mode != "corrupt-data" && (e != nil || res.Reason != "checks_failed" || !res.DataVerification.Passed)) {
			t.Fatalf("negative %+v %v", res, e)
		}
		original, _ := os.ReadFile(filepath.Join(root, sourcePath))
		if string(original) != string(good) {
			t.Fatal("original changed")
		}
	}
}
