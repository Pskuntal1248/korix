package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"go.yaml.in/yaml/v3"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Production authenticated onboarding/run/result/export/reopen with the production
// graph/source backends and actual app/TCP/SQLite/Python protocol processes.
// Docker replies and agent choices are simulated. No model calls or Docker proof.
func TestGraphSourceAPIProductionLifecycle(t *testing.T) { graphSourceAPILifecycle(t, false, false) }
func TestNodeSQLiteGraphSourceAPIProductionLifecycle(t *testing.T) {
	graphSourceAPILifecycle(t, true, false)
}
func TestConfirmedProjectGraphSourceAPIProductionLifecycle(t *testing.T) {
	graphSourceAPILifecycle(t, true, true)
}
func graphSourceAPILifecycle(t *testing.T, nodeDB, snapshot bool) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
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
	for _, mode := range []string{"passed", "failed", "cancelled", "unstable", "stability-cancelled"} {
		t.Run(mode, func(t *testing.T) {
			root, e := filepath.Abs("../..")
			if e != nil {
				t.Fatal(e)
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
			if nodeDB {
				sourcePath = "test/multiservice/node-sqlite/server.js"
				sourceFile = "server.js"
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
			s.Agent.LLM = nil
			s.Agent.Tools = []string{"http_get", "service_status", "read_source", "write_source", "rebuild_app", "submit"}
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
			profile, e := yaml.Marshal(map[string]any{"apiVersion": "korix/onboarding-v1alpha1", "stability": &scenario.Stability{Samples: 2, Interval: scenario.Duration{Duration: time.Second}}, "name": "graph-source", "source": cfg, "compose": s.App.Compose.File, "primary": s.App.Compose.Service, "incident": scenario.Incident{ID: "source-behavior-regression", Version: "2", Target: "db", Key: sourceFile, Value: "broken.py", ExpectedCheck: "up"}, "agent": s.Agent, "checks": s.Checks, "preserve": s.Preserve, "data": s.App.Data, "restart": s.RestartProbe, "limits": s.Limits})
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
			history := t.TempDir()
			var b *graphbackend.Backend
			var preparedAgentImage string
			oldFactory := newGraphAgentBackend
			defer func() { newGraphAgentBackend = oldFactory }()
			newGraphAgentBackend = func(runID, project string, policy application.Policy) *graphbackend.Backend {
				b = graphbackend.NewOS(runID, project, policy)
				sourceImages := map[string]string{}
				launchedImages := map[string]string{}
				sourceImage := "sha256:" + strings.Repeat("b", 64)
				candidateScript := ""
				buildSequence := 0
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
								if strings.HasPrefix(a[i+1], "korix-agent:") {
									preparedAgentImage = image
								}
							}
						}
						if strings.HasSuffix(a[len(a)-1], "source-candidate") {
							candidateScript = filepath.Join(a[len(a)-1], sourceFile)
						}
					case "network":
						if a[1] == "inspect" {
							return `{"korix.run":"` + b.RunID + `","korix.managed":"true"}`, nil
						}

					case "container", "image":
						if a[1] != "inspect" {
							return "", nil
						}
						if a[3] == dockercli.InvariantFormat {
							extra := "\nnetwork \"korix-net-" + b.RunID + "\""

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
							if mode == "unstable" && strings.HasSuffix(a[len(a)-1], "-api") {
								events, _ := os.ReadFile(filepath.Join(history, b.RunID, "ledger.jsonl"))
								if strings.Contains(string(events), `"phase":"repair-stability-sample"`) {
									memory = "2"
								}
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
						return fmt.Sprintf(`[{"Name":%q,"Labels":{"korix.run":%q,"korix.managed":"true"}}]`, volume, b.RunID), nil
					case "port":
						return "127.0.0.1:" + apiPort, nil
					case "inspect":
						return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "RECORDS_MODE="+dbEnv), nil
					case "exec":
						if a[1] != "korix-relay-"+b.RunID+"-db" || a[len(a)-2] != "db" || a[len(a)-1] != "8081" {
							return "", fmt.Errorf("wrong fixed probe")
						}
						conn, e := net.DialTimeout("tcp", "127.0.0.1:"+dbPort, time.Second)
						if e != nil {
							return "", &dockercli.ExitError{Code: 3}
						}
						conn.Close()
					case "rm":
						if a[len(a)-1] == "korix-app-"+b.RunID+"-db" {
							stopDB()
						}
					case "restart", "start":
						if strings.HasSuffix(a[len(a)-1], "-db") {
							stopDB()
							script := sourcePath
							if candidateScript != "" {
								script = candidateScript
							}
							dbProcess = startProcess(script, dbPort, "TEST_DATABASE="+database, "RECORDS_MODE="+dbEnv)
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
							dbProcess = startProcess(script, dbPort, "TEST_DATABASE="+database, "RECORDS_MODE="+dbEnv)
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

				original := b.Exec
				envs := map[string][]string{}
				b.Exec = func(c context.Context, a ...string) (string, error) {
					if a[0] == "run" {
						name := ""
						values := []string{}
						for i, arg := range a {
							if i+1 < len(a) {
								if arg == "--name" {
									name = a[i+1]
								}
								if arg == "-e" {
									values = append(values, a[i+1])
								}
							}
						}
						envs[name] = values
					}
					if len(a) > 4 && a[0] == "container" && a[1] == "inspect" && a[3] == dockerbackend.RunningStateFormat {
						return `{"running":true}`, nil
					}
					if len(a) > 4 && a[0] == "container" && a[1] == "inspect" && strings.HasPrefix(a[3], "{{range .Config.Env}}") {
						out := ""
						for _, entry := range envs[a[len(a)-1]] {
							k, _, _ := strings.Cut(entry, "=")
							quoted, _ := json.Marshal(k)
							if strings.Contains(a[3], string(quoted)) {
								v, _ := json.Marshal(entry)
								out += string(v) + "\n"
							}
						}
						return out, nil
					}
					return original(c, a...)
				}
				return b
			}

			st, e := runstore.Open(history)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { st.Close() }()
			svc, e := execution.New(st)
			if e != nil {
				t.Fatal(e)
			}
			project := serverProject{ID: "graph-source", Name: "Graph source", Project: root, Policy: filepath.Join(root, "test/multiservice/runtime-policy.json")}
			api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
			if e = configureOnboarding(api, []serverProject{project}, history); e != nil {
				t.Fatal(e)
			}
			request := func(method, path string, v any) *httptest.ResponseRecorder {
				var raw []byte
				if v != nil {
					raw, _ = json.Marshal(v)
				}
				req := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(string(raw)))
				req.Header.Set("Authorization", "Bearer test")
				req.Header.Set("Idempotency-Key", mode)
				w := httptest.NewRecorder()
				api.ServeHTTP(w, req)
				return w
			}
			input := localapi.OnboardRequest{ProjectID: project.ID, ProfileYAML: string(profile)}
			originalRoot := root
			var projectPlan sourceprep.ProjectPlan
			if snapshot {
				files := []string{}
				filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
					if e != nil {
						return e
					}
					if !d.IsDir() {
						rel, _ := filepath.Rel(root, path)
						files = append(files, filepath.ToSlash(rel))
					}
					return nil
				})
				// Operator policy stays outside copied project, read through its original path.
				selected := []string{}
				for _, p := range files {
					if p != "test/multiservice/runtime-policy.json" {
						selected = append(selected, p)
					}
				}
				spec := &sourceprep.ProjectSpec{Files: selected}
				planResponse := request("POST", "/v1/project-plan", map[string]any{"project_id": project.ID, "project_snapshot": spec})
				if planResponse.Code != 200 || json.Unmarshal(planResponse.Body.Bytes(), &projectPlan) != nil {
					t.Fatal(planResponse.Code, planResponse.Body.String())
				}
				input.ProjectSnapshot = spec
				if denied := request("POST", "/v1/onboarding", input); denied.Code != 422 {
					t.Fatal("unconfirmed project accepted", denied.Code)
				}
				input.ConfirmProject = projectPlan.Digest
				originalFile, _ := os.ReadFile(filepath.Join(root, sourcePath))
				os.WriteFile(filepath.Join(root, sourcePath), []byte("stale before registration"), 0600)
				if denied := request("POST", "/v1/onboarding", input); denied.Code != 422 {
					t.Fatal("changed confirmed input accepted", denied.Code)
				}
				os.WriteFile(filepath.Join(root, sourcePath), originalFile, 0600)
			}
			w := request("POST", "/v1/onboarding", input)
			if w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			var reg localapi.Registration
			if e = json.Unmarshal(w.Body.Bytes(), &reg); e != nil {
				t.Fatal(e)
			}
			if snapshot {
				root = filepath.Join(history, ".onboarding", ".projects", projectPlan.Digest)
				if e = sourceprep.VerifyProject(root, projectPlan); e != nil {
					t.Fatal(e)
				}
				// Original source/replacement changes cannot alter already confirmed snapshot.
				os.WriteFile(filepath.Join(originalRoot, sourcePath), []byte("changed original source"), 0600)
				os.WriteFile(filepath.Join(originalRoot, "broken.py"), []byte("changed original fixture"), 0600)
			}
			oldStart, oldExec := agentStart, agentExec
			defer func() { agentStart = oldStart; agentExec = oldExec }()
			ready := make(chan struct{})
			var proc *pipeProc
			agentStart = func(c context.Context, a ...string) (dockercli.Proc, error) {
				reqR, reqW := io.Pipe()
				resR, resW := io.Pipe()
				proc = &pipeProc{in: resW, out: reqR, agentIn: resR, agentW: reqW, done: make(chan struct{})}
				close(ready)
				if mode == "cancelled" {
					return proc, nil
				}
				content := string(good)
				if mode == "failed" {
					content = bad
				}
				qs := []gateway.Request{{Tool: "read_source", Args: map[string]string{"path": sourceFile}}, {Tool: "write_source", Args: map[string]string{"path": sourceFile, "content": content}}, {Tool: "rebuild_app"}, {Tool: "submit"}}
				encoded, _ := json.Marshal(qs)
				cmd := exec.CommandContext(c, python, "-c", `import json,sys
for q in json.loads(sys.argv[1]):
 print(json.dumps(q),flush=True)
 if not json.loads(sys.stdin.readline()).get('ok'): raise SystemExit(3)
`, string(encoded))
				cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
				cmd.Stdin = resR
				cmd.Stdout = reqW
				if e := cmd.Start(); e != nil {
					return nil, e
				}
				go func() { cmd.Wait(); reqW.Close() }()
				return proc, nil
			}
			agentExec = func(_ context.Context, a ...string) (string, error) {
				if len(a) > 1 && a[0] == "container" && a[1] == "inspect" {
					return preparedAgentImage, nil
				}
				if proc != nil {
					proc.Kill()
					proc.in.Close()
				}
				return "", nil
			}
			w = request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: reg.Experiment.ID})
			if w.Code != 202 {
				t.Fatal(w.Code, w.Body.String())
			}
			var row runstore.Record
			if e = json.Unmarshal(w.Body.Bytes(), &row); e != nil {
				t.Fatal(e)
			}
			if mode == "stability-cancelled" {
				deadline := time.Now().Add(10 * time.Second)
				found := false
				for time.Now().Before(deadline) {
					events, _ := os.ReadFile(filepath.Join(history, row.ID, "ledger.jsonl"))
					if strings.Contains(string(events), `"phase":"repair-stability-sample"`) {
						found = true
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
				if !found {
					t.Fatal("stability sample not reached")
				}
				if w = request("POST", "/v1/runs/"+row.ID+"/cancel", nil); w.Code != 202 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			if mode == "cancelled" {
				select {
				case <-ready:
				case <-time.After(10 * time.Second):
					t.Fatal("agent not reached")
				}
				if w = request("POST", "/v1/runs/"+row.ID+"/cancel", nil); w.Code != 202 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			if e = svc.Wait(ctx); e != nil {
				t.Fatal(e)
			}
			record, e := st.Get(row.ID)
			wantState := mode
			if mode == "unstable" {
				wantState = "failed"
			}
			if mode == "stability-cancelled" {
				wantState = "cancelled"
			}
			if e != nil || record.State != wantState || record.Cleanup != "complete" {
				events, _ := os.ReadFile(filepath.Join(history, row.ID, "events.jsonl"))
				t.Fatalf("state %s error %v result %s events %s", record.State, e, record.Result, events)
			}
			if nodeDB {
				receipt, e := os.ReadFile(filepath.Join(history, row.ID, "acknowledged-work.jsonl"))
				if e != nil || strings.Count(string(receipt), `"state":"acknowledged"`) != 2 {
					t.Fatalf("private durable ACK history %s %v", receipt, e)
				}
			}
			st.Close()
			st, e = runstore.Open(history)
			if e != nil {
				t.Fatal(e)
			}
			svc, e = execution.New(st)
			if e != nil {
				t.Fatal(e)
			}
			api.Service = svc
			restored := &localapi.Server{Execute: map[string]execution.Execute{}}
			if e = configureOnboarding(restored, []serverProject{project}, history); e != nil || restored.Execute[reg.Experiment.ID] == nil {
				t.Fatal("registration lost", e)
			}
			for _, suffix := range []string{"result", "export"} {
				w = request("GET", "/v1/runs/"+row.ID+"/"+suffix, nil)
				if w.Code != 200 || !strings.Contains(w.Body.String(), `"source_repair"`) || strings.Contains(w.Body.String(), "app.py") || strings.Contains(w.Body.String(), "source_sha256") || strings.Contains(w.Body.String(), "request_sha256") || strings.Contains(w.Body.String(), "acknowledged-eleven") || strings.Contains(w.Body.String(), root) {
					t.Fatal(suffix, w.Code, w.Body.String())
				}
			}
			w = request("GET", "/v1/runs/"+row.ID+"/export", nil)
			var exp localapi.HistoryExport
			if e = json.Unmarshal(w.Body.Bytes(), &exp); e != nil {
				t.Fatal(e)
			}
			if !exp.Coverage.Terminal || !exp.Coverage.ResultAvailable || exp.Coverage.Cleanup != "complete" {
				t.Fatal(exp.Coverage)
			}
			var result struct {
				Ack             *ackwork.Report `json:"acknowledged_work"`
				Passed          bool            `json:"passed"`
				Scored          bool            `json:"scored"`
				Reason          string          `json:"reason"`
				FaultManifested bool            `json:"fault_manifested"`
				Runtime         *struct {
					Passed bool `json:"passed"`
				} `json:"runtime_invariants"`
				Stability *struct {
					Verified bool `json:"verified"`
					Passed   bool `json:"passed"`
					Samples  int  `json:"samples"`
				} `json:"stability"`
				Source *sourcerepair.Summary `json:"source_repair"`
				Data   *struct {
					Passed bool `json:"passed"`
				} `json:"data_verification"`
				Restart *struct {
					Passed bool `json:"passed"`
				} `json:"restart_probe"`
			}
			if e = json.Unmarshal(exp.Run.Result, &result); e != nil {
				t.Fatal(e)
			}
			want := 2
			if mode == "cancelled" {
				want = 1
			}
			if result.Source == nil || !result.Source.Snapshot || result.Source.Deployments != want || result.Source.EvidenceFailed || !result.Source.LastDeploymentConfirmed {
				t.Fatalf("source summary %+v", result.Source)
			}
			if nodeDB && (result.Ack == nil || result.Ack.Acknowledged != 2 || !result.Ack.Verified || !result.Ack.Passed) {
				t.Fatal("ACK history lost", string(exp.Run.Result))
			}
			if mode == "passed" && (result.Stability == nil || !result.Stability.Verified || !result.Stability.Passed || result.Stability.Samples != 2 || !result.Passed || !result.Scored || !result.FaultManifested || result.Runtime == nil || !result.Runtime.Passed || result.Data == nil || !result.Data.Passed || result.Restart == nil || !result.Restart.Passed) {
				t.Fatal(string(exp.Run.Result))
			}
			if nodeDB {
				code, view, se := do("inspect-run", "--out", filepath.Join(history, row.ID))
				if code != 0 || !strings.Contains(view, `"state": "receipts_complete_backing_unverified"`) || !strings.Contains(view, `"retry_allowed": false`) {
					t.Fatal("receipt assessment reopen", code, view, se)
				}
			}
			original, _ := os.ReadFile(filepath.Join(root, sourcePath))
			if string(original) != string(good) {
				t.Fatal("original mutated")
			}
			if mode == "unstable" && (!result.Scored || result.Passed || result.Reason != "repair_not_stable" || result.Stability == nil || !result.Stability.Verified || result.Stability.Passed || result.Stability.Samples != 2) {
				t.Fatal(string(exp.Run.Result))
			}
			if mode == "stability-cancelled" && (result.Scored || result.Passed || result.Stability == nil || result.Stability.Verified || result.Stability.Samples != 1) {
				t.Fatal(string(exp.Run.Result))
			}
			if mode == "failed" && (!result.Scored || result.Passed || result.Reason != "checks_failed" || result.Runtime == nil || !result.Runtime.Passed || result.Data == nil || !result.Data.Passed) {
				t.Fatal(string(exp.Run.Result))
			}
			// Reopen the real private source/deployment journal through the existing CLI.
			dir, e := st.Directory(row.ID)
			if e != nil {
				t.Fatal(e)
			}
			var inspected, errs bytes.Buffer
			if code := inspectCmd([]string{"--out", dir}, &inspected, &errs); code != 0 {
				t.Fatal(code, errs.String())
			}
			var artifacts map[string]json.RawMessage
			if e = json.Unmarshal(inspected.Bytes(), &artifacts); e != nil {
				t.Fatal(e)
			}
			var sourceRecovery sourcerepair.Recovery
			if e = json.Unmarshal(artifacts["source_recovery"], &sourceRecovery); e != nil || !sourceRecovery.JournalVerified || !sourceRecovery.CandidateVerified || sourceRecovery.Pending != "" || sourceRecovery.ResumeAllowed || sourceRecovery.Deployments != want {
				t.Fatal("source recovery classification", sourceRecovery, e)
			}
			var events []sourcerepair.Event
			if e = json.Unmarshal(artifacts["source-repair.jsonl"], &events); e != nil {
				t.Fatal(e)
			}
			snapshots, deploys := 0, 0
			for _, ev := range events {
				if ev.Stage == "snapshot" {
					snapshots++
				}
				if strings.HasSuffix(ev.Stage, "_deployed") {
					deploys++
				}
			}
			if snapshots != 1 || deploys != want {
				t.Fatalf("missing durable source events %+v", events)
			}
			if snapshot {
				os.WriteFile(filepath.Join(root, "test/multiservice/node-sqlite/unselected.js"), []byte("unselected input"), 0600)
				stale := &localapi.Server{Execute: map[string]execution.Execute{}}
				if e = configureOnboarding(stale, []serverProject{project}, history); e != nil || stale.Execute[reg.Experiment.ID] != nil {
					t.Fatal("extra graph input restored", e)
				}
				if _, e = api.Execute[reg.Experiment.ID](context.Background(), "run-stale-snapshot", t.TempDir(), func(string, any) error { return nil }); e == nil {
					t.Fatal("stale graph closure executed")
				}
				os.Remove(filepath.Join(root, "test/multiservice/node-sqlite/unselected.js"))
				os.WriteFile(project.Policy, []byte("changed operator policy"), 0600)
				policyStale := &localapi.Server{Execute: map[string]execution.Execute{}}
				if e = configureOnboarding(policyStale, []serverProject{project}, history); e != nil || policyStale.Execute[reg.Experiment.ID] != nil {
					t.Fatal("changed operator policy restored snapshot", e)
				}

			}

		})
	}
}
