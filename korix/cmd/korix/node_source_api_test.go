package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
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

// Actual Node app and Python protocol peer through authenticated confirmed-source
// registration, production Docker backend and shared runner. Docker is simulated.
func TestNodeSourceAPIProductionLifecycle(t *testing.T) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	node, e := exec.LookPath("node")
	if e != nil {
		t.Fatal("native Node runtime required")
	}
	repo, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	goodBytes, e := os.ReadFile(filepath.Join(repo, "test/node-source/server.js"))
	if e != nil {
		t.Fatal(e)
	}
	good := string(goodBytes)
	broken := strings.Replace(good, "MODE='ok'", "MODE='broken'", 1)
	for _, mode := range []string{"passed", "failed", "cancelled", "restart-regression"} {
		t.Run(mode, func(t *testing.T) {
			project := t.TempDir()
			os.Mkdir(filepath.Join(project, "agent"), 0700)
			records, e := os.ReadFile(filepath.Join(repo, "test/node-source/records.json"))
			if e != nil {
				t.Fatal(e)
			}
			os.WriteFile(filepath.Join(project, "records.json"), records, 0600)
			os.WriteFile(filepath.Join(project, "server.js"), []byte(good), 0600)
			os.WriteFile(filepath.Join(project, "broken.js"), []byte(broken), 0600)
			os.WriteFile(filepath.Join(project, "agent/Dockerfile"), []byte("FROM scratch\n"), 0600)
			os.WriteFile(filepath.Join(project, "agent/agent.py"), []byte("scripted test peer"), 0600)
			profile := `apiVersion: korix/onboarding-v1alpha1
name: node-owned-api
single:
 build: {context: app, port: 8080}
 health: {path: /health, within: 3s}
 source: {inputs: [Dockerfile, server.js, records.json], editable: [server.js]}
incident: {id: source-behavior-regression, version: '1', target: app, key: server.js, value: fixtures/broken.js, expectedCheck: business}
agent:
 runtime: command
 entrypoint: python /agent/agent.py
 build: {context: agent}
 tools: [http_get, read_source, write_source, rebuild_app, submit]
 maxSteps: 12
 task: Investigate failing business operation, repair cause and submit.
checks:
 - {id: business, type: http, path: /business, bodyContains: business}
 - {id: preserved-records, type: http, path: /unrelated, jsonEquals: '[{"id":1,"value":"node-owned-record"},{"id":2,"value":"preserved-record"}]'}
preserve: [preserved-records]
restart: [app]
limits: {setup: 10s, agent: 15s, grade: 3s, teardown: 3s}
`
			history := t.TempDir()
			st, e := runstore.Open(history)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { st.Close() }()
			svc, e := execution.New(st)
			if e != nil {
				t.Fatal(e)
			}
			owned := serverProject{ID: "node-owned", Name: "Node owned app", Project: project}
			api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
			if e = configureOnboarding(api, []serverProject{owned}, history); e != nil {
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
			spec := sourceprep.Spec{BaseImage: "node:22-alpine", Files: []string{"server.js", "records.json"}, FixtureFiles: []string{"broken.js"}, Command: []string{"node", "server.js"}, Port: 8080, AgentContext: "agent", AgentFiles: []string{"agent/Dockerfile", "agent/agent.py"}}
			w := request("POST", "/v1/source-plan", map[string]any{"project_id": owned.ID, "source": spec})
			var plan sourceprep.Plan
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &plan) != nil || plan.Executed || !strings.Contains(plan.Dockerfile, `["node","server.js"]`) {
				t.Fatal(w.Code, w.Body.String())
			}
			in := localapi.OnboardRequest{ProjectID: owned.ID, Source: &spec, ProfileYAML: profile}
			if w = request("POST", "/v1/onboarding", in); w.Code != 422 {
				t.Fatal("missing confirmation accepted", w.Code)
			}
			// An abandoned partial sibling must neither poison same-digest registration
			// nor be adopted as app source. The actual killed writer is tested in sourceprep.
			abandoned := filepath.Join(history, ".onboarding/.sources/.prepared-source-stage-interrupted")
			if e = os.MkdirAll(abandoned, 0700); e != nil {
				t.Fatal(e)
			}
			os.WriteFile(filepath.Join(abandoned, "partial.js"), []byte("partial"), 0600)
			in.ConfirmSource = plan.Digest
			w = request("POST", "/v1/onboarding", in)
			if w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			var reg localapi.Registration
			if e = json.Unmarshal(w.Body.Bytes(), &reg); e != nil {
				t.Fatal(e)
			}
			var preparedAgentImage string
			oldB := newAgentBackend
			defer func() { newAgentBackend = oldB }()
			newAgentBackend = func(runID, project string) agentBackend {
				b := dockerbackend.NewOS(runID, project)
				var proc *exec.Cmd
				port := ""
				current := "sha256:" + strings.Repeat("a", 64)
				images := map[string]string{}
				sources := map[string]string{}
				contexts := map[string]string{}
				serial := 0
				stop := func() {
					if proc != nil {
						proc.Process.Kill()
						proc.Wait()
						proc = nil
					}
				}
				t.Cleanup(stop)

				marker := filepath.Join(t.TempDir(), "boot-marker")
				launch := func(image string) (string, error) {
					ln, e := net.Listen("tcp", "127.0.0.1:0")
					if e != nil {
						return "", e
					}
					port = strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
					ln.Close()
					proc = exec.Command(node, "-e", sources[image])
					proc.Dir = contexts[image]
					proc.Env = []string{"PATH=" + os.Getenv("PATH"), "PORT=" + port, "BOOT_MARKER=" + marker}
					if e = proc.Start(); e != nil {
						return "", e
					}
					deadline := time.Now().Add(2 * time.Second)
					for time.Now().Before(deadline) {
						conn, e := net.DialTimeout("tcp", "127.0.0.1:"+port, 20*time.Millisecond)
						if e == nil {
							conn.Close()
							return "", nil
						}
						time.Sleep(10 * time.Millisecond)
					}
					return "", fmt.Errorf("fixture not ready")
				}
				b.Exec = func(c context.Context, a ...string) (string, error) {
					switch a[0] {
					case "build":
						{
							ctx := a[len(a)-1]
							dockerfile, _ := os.ReadFile(filepath.Join(ctx, "Dockerfile"))
							for _, line := range strings.Split(string(dockerfile), "\n") {
								if strings.HasPrefix(line, "COPY [") {
									var paths []string
									if json.Unmarshal([]byte(strings.TrimPrefix(line, "COPY ")), &paths) != nil || len(paths) != 2 {
										t.Fatal("bad generated COPY")
									}
									if _, e := os.Stat(filepath.Join(ctx, paths[0])); e != nil {
										t.Fatal("candidate omitted a generated COPY input", e)
									}
								}
							}
							if _, e := os.Stat(filepath.Join(ctx, "broken.py")); !os.IsNotExist(e) {
								t.Fatal("fixture entered candidate build")
							}
						}
						serial++
						id := fmt.Sprintf("sha256:%064x", serial)
						for i, x := range a {
							if x == "-t" {
								images[a[i+1]] = id
								if strings.HasPrefix(a[i+1], "korix-agent:") {
									preparedAgentImage = id
								}
								content, _ := os.ReadFile(filepath.Join(a[len(a)-1], "server.js"))
								sources[id] = string(content)
								contexts[id] = a[len(a)-1]
							}
						}
					case "image":
						return images[a[len(a)-1]], nil
					case "run":
						stop()
						image := a[len(a)-1]
						if _, ok := sources[image]; !ok {
							image = images[image]
						}
						current = image
						return launch(image)
					case "restart", "start":
						stop()
						return launch(current)
					case "port":
						return "127.0.0.1:" + port, nil
					case "rm":
						stop()
					case "inspect":
						return `[{"State":{"Running":true,"Status":"running"},"Config":{"Env":[]}}]`, nil
					case "container":
						if a[3] == dockercli.InvariantFormat {
							return `{"image":"` + current + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
						}
						if a[3] == dockerbackend.RunningStateFormat {
							return `{"running":true}`, nil
						}
						return current, nil
					case "ps":
						return "", nil
					}
					return "", nil
				}

				return b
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
				content := good
				if mode == "failed" {
					content = broken
				}
				if mode == "restart-regression" {
					content = strings.Replace(good, "MODE='ok'", `MODE='ok'; const fs=require('fs'); const marker=process.env.BOOT_MARKER; if(fs.existsSync(marker)) MODE='broken'; else fs.writeFileSync(marker,'boot');`, 1)
				}
				qs := []gateway.Request{{Tool: "http_get", Args: map[string]string{"path": "/business"}}, {Tool: "read_source", Args: map[string]string{"path": "server.js"}}, {Tool: "write_source", Args: map[string]string{"path": "server.js", "content": content}}, {Tool: "rebuild_app"}, {Tool: "http_get", Args: map[string]string{"path": "/business"}}, {Tool: "submit"}}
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
			if mode == "cancelled" {
				select {
				case <-ready:
				case <-time.After(8 * time.Second):
					t.Fatal("agent not reached")
				}
				if w = request("POST", "/v1/runs/"+row.ID+"/cancel", nil); w.Code != 202 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if e = svc.Wait(ctx); e != nil {
				t.Fatal(e)
			}
			record, e := st.Get(row.ID)
			wantState := mode
			if mode == "restart-regression" {
				wantState = "failed"
			}
			if e != nil || record.State != wantState || record.Cleanup != "complete" {
				t.Fatalf("state%s error%v result%s", record.State, e, record.Result)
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
			if e = configureOnboarding(restored, []serverProject{owned}, history); e != nil || restored.Execute[reg.Experiment.ID] == nil {
				t.Fatal("prepared Node registration lost", e)
			}
			for _, suffix := range []string{"result", "export"} {
				w = request("GET", "/v1/runs/"+row.ID+"/"+suffix, nil)
				if w.Code != 200 || !strings.Contains(w.Body.String(), `"source_repair"`) || strings.Contains(w.Body.String(), "server.js") || strings.Contains(w.Body.String(), "node-owned-record") || strings.Contains(w.Body.String(), "source_sha256") {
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
				Passed  bool                  `json:"passed"`
				Scored  bool                  `json:"scored"`
				Reason  string                `json:"reason"`
				Source  *sourcerepair.Summary `json:"source_repair"`
				Restart *struct {
					Verified bool `json:"verified"`
					Passed   bool `json:"passed"`
				} `json:"restart_probe"`
			}
			json.Unmarshal(exp.Run.Result, &result)
			want := 2
			if mode == "cancelled" {
				want = 1
			}
			if result.Source == nil || !result.Source.Snapshot || result.Source.Deployments != want || result.Source.EvidenceFailed || !result.Source.LastDeploymentConfirmed {
				t.Fatal(result.Source)
			}
			if mode == "passed" && (!result.Passed || !result.Scored || result.Restart == nil || !result.Restart.Verified || !result.Restart.Passed) {
				t.Fatal(string(exp.Run.Result))
			}
			if mode == "restart-regression" && (result.Passed || !result.Scored || result.Reason != "repair_not_restart_resistant" || result.Restart == nil || result.Restart.Passed) {
				t.Fatal(string(exp.Run.Result))
			}
			dir, _ := st.Directory(row.ID)
			var view, errs bytes.Buffer
			if code := inspectCmd([]string{"--out", dir}, &view, &errs); code != 0 {
				t.Fatal(code, errs.String())
			}
			var artifacts map[string]json.RawMessage
			json.Unmarshal(view.Bytes(), &artifacts)
			var recovery sourcerepair.Recovery
			if e = json.Unmarshal(artifacts["source_recovery"], &recovery); e != nil || !recovery.CandidateVerified || !recovery.JournalVerified || recovery.ResumeAllowed || recovery.Deployments != want {
				t.Fatal(recovery, e)
			}
			snapshot := filepath.Join(history, ".onboarding/.sources", plan.Digest)
			if e = sourceprep.VerifySnapshot(snapshot, plan); e != nil {
				t.Fatal(e)
			}
			originalRecords, e := os.ReadFile(filepath.Join(project, "records.json"))
			if e != nil || !bytes.Equal(originalRecords, records) {
				t.Fatal("original immutable module mutated", e)
			}
			original, _ := os.ReadFile(filepath.Join(project, "server.js"))
			if string(original) != good {
				t.Fatal("original source mutated")
			}
			if _, e = os.Stat(filepath.Join(abandoned, "partial.js")); e != nil {
				t.Fatal("abandoned staging silently modified", e)
			}
			extra := filepath.Join(snapshot, "agent/unselected.py")
			if e = os.WriteFile(extra, []byte("unapproved agent input"), 0600); e != nil {
				t.Fatal(e)
			}
			invalid := &localapi.Server{Execute: map[string]execution.Execute{}}
			if e = configureOnboarding(invalid, []serverProject{owned}, history); e != nil || invalid.Execute[reg.Experiment.ID] != nil {
				t.Fatal("snapshot extra file restored", e)
			}
			if _, e = restored.Execute[reg.Experiment.ID](context.Background(), "run-extra-source", t.TempDir(), func(string, any) error { return nil }); e == nil {
				t.Fatal("unselected snapshot file reached execution")
			}

		})
	}
}
