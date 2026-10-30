package dockerbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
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
)

type sourceAgent func(context.Context) error

func (f sourceAgent) Run(c context.Context) error { return f(c) }

// Trusted fixtures execute actual Python or Node; all Docker replies are simulated.
func TestNativeSourceRepairWithFakeDocker(t *testing.T)     { nativeSourceRepair(t, false) }
func TestNativeNodeSourceRepairWithFakeDocker(t *testing.T) { nativeSourceRepair(t, true) }
func nativeSourceRepair(t *testing.T, nodeApp bool) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit native Python required")
	}
	node := ""
	if nodeApp {
		var e error
		node, e = exec.LookPath("node")
		if e != nil {
			t.Fatal("explicit Node native compatibility check requires node")
		}
	}
	repo, _ := filepath.Abs("../..")
	good := `import http.server,os
class H(http.server.BaseHTTPRequestHandler):
 def do_GET(self):
  self.send_response(200 if self.path in ['/health','/unrelated'] or MODE=='ok' else 503);self.end_headers();self.wfile.write(b'business' if MODE=='ok' else b'broken')
 def log_message(self,*a): pass
MODE='ok'
http.server.HTTPServer(('127.0.0.1',int(os.environ['PORT'])),H).serve_forever()
`
	sourceFile := "app.py"
	baseImage := "python:3.12-slim"
	command := []string{"python", "app.py"}
	appRuntime := python
	if nodeApp {
		b, e := os.ReadFile(filepath.Join(repo, "test/node-source/server.js"))
		if e != nil {
			t.Fatal(e)
		}
		good = string(b)
		sourceFile = "server.js"
		baseImage = "node:22-alpine"
		command = []string{"node", "server.js"}
		appRuntime = node
	}
	broken := strings.Replace(good, "MODE='ok'", "MODE='broken'", 1)
	for _, mode := range []string{"repair", "wrong-repair", "no-rebuild", "restart-regression", "prepared-source"} {
		t.Run(mode, func(t *testing.T) {
			project := t.TempDir()
			os.Mkdir(filepath.Join(project, "app"), 0700)
			os.Mkdir(filepath.Join(project, "agent"), 0700)
			argv, _ := json.Marshal(command)
			os.WriteFile(filepath.Join(project, "app/Dockerfile"), []byte("FROM "+baseImage+"\nWORKDIR /app\nCOPY "+sourceFile+" .\nCMD "+string(argv)+"\n"), 0600)
			os.WriteFile(filepath.Join(project, "app/"+sourceFile), []byte(good), 0600)
			os.WriteFile(filepath.Join(project, "broken.py"), []byte(broken), 0600)
			os.WriteFile(filepath.Join(project, "agent/Dockerfile"), []byte("FROM scratch\n"), 0600)
			yml := `apiVersion: korix/onboarding-v1alpha1
name: source-repair
single:
 build: {context: app, port: 8080}
 health: {path: /health, within: 3s}
 source: {inputs: [Dockerfile, app.py], editable: [app.py]}
incident: {id: source-behavior-regression, version: '1', target: app, key: app.py, value: broken.py, expectedCheck: business}
agent:
 runtime: command
 entrypoint: python /agent/agent.py
 build: {context: agent}
 tools: [http_get, read_source, write_source, rebuild_app, llm, submit]
 llm: {endpoint: https://placeholder.invalid, model: scripted, keyEnv: KORIX_SYNTHETIC_TEST_KEY, maxTokens: 512, maxCalls: 10, maxCostUSD: 0.05, inPricePerM: 1, outPricePerM: 1}
 maxSteps: 20
 task: Diagnose the declared editable application source and repair business serving behavior without breaking unrelated routes.
checks:
 - {id: business, type: http, path: /business, bodyContains: business}
 - {id: unrelated, type: http, path: /unrelated}
preserve: [unrelated]
restart: [app]
limits: {setup: 10s, agent: 15s, grade: 3s, teardown: 3s}
`
			if nodeApp {
				records, e := os.ReadFile(filepath.Join(repo, "test/node-source/records.json"))
				if e != nil {
					t.Fatal(e)
				}
				os.WriteFile(filepath.Join(project, "app/records.json"), records, 0600)
				os.WriteFile(filepath.Join(project, "records.json"), records, 0600)
				yml = strings.Replace(yml, "inputs: [Dockerfile, app.py]", "inputs: [Dockerfile, app.py, records.json]", 1)
				yml = strings.Replace(yml, "id: unrelated, type: http, path: /unrelated", "id: unrelated, type: http, path: /unrelated, jsonEquals: '[{\"id\":1,\"value\":\"node-owned-record\"},{\"id\":2,\"value\":\"preserved-record\"}]'", 1)
			}
			if nodeApp {
				yml = strings.ReplaceAll(yml, "app.py", sourceFile)
			}
			if mode == "repair" {
				yml += "workload: {duringRepair: true, maxDuringSamples: 6, samples: 2, interval: 1s, checks: [business]}\n"
			}
			originalProject := project
			if mode == "prepared-source" {
				os.WriteFile(filepath.Join(project, sourceFile), []byte(good), 0600)
				os.WriteFile(filepath.Join(project, "agent/agent.py"), []byte("test agent"), 0600)
				spec := sourceprep.Spec{BaseImage: baseImage, Files: []string{sourceFile}, FixtureFiles: []string{"broken.py"}, Command: command, Port: 8080, AgentContext: "agent", AgentFiles: []string{"agent/Dockerfile", "agent/agent.py"}}
				if nodeApp {
					spec.Files = append(spec.Files, "records.json")
				}
				plan, e := sourceprep.Prepare(context.Background(), project, spec)
				if e != nil {
					t.Fatal(e)
				}
				dest := filepath.Join(t.TempDir(), "prepared")
				if e = sourceprep.Materialize(context.Background(), project, dest, plan); e != nil {
					t.Fatal(e)
				}
				project = dest
				yml = strings.Replace(yml, "value: broken.py", "value: fixtures/broken.py", 1)
			}
			pp := filepath.Join(project, "profile.yaml")
			os.WriteFile(pp, []byte(yml), 0600)
			compiler := exec.Command("go", "run", "./cmd/korix", "onboard", "--project", project, "--scenario", pp)
			compiler.Dir = repo
			raw, e := compiler.Output()
			if e != nil {
				t.Fatal("public onboarding", e, string(e.(*exec.ExitError).Stderr))
			}
			s, e := scenario.Parse(strings.NewReader(string(raw)))
			if e != nil {
				t.Fatal(e)
			}
			p, e := sourcerepair.Prepare(filepath.Join(project, "app"), *s.App.Source)
			if e != nil {
				t.Fatal(e)
			}
			b := NewOS("run-source-native", project)
			events := []sourcerepair.Event{}
			b.ConfigureSource(p, filepath.Join(t.TempDir(), "candidate"), func(ev sourcerepair.Event) error { events = append(events, ev); return nil })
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
			defer stop()

			marker := filepath.Join(t.TempDir(), "boot-marker")
			launch := func(image string) (string, error) {
				ln, e := net.Listen("tcp", "127.0.0.1:0")
				if e != nil {
					return "", e
				}
				port = strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
				ln.Close()
				if nodeApp {
					proc = exec.Command(appRuntime, "-e", sources[image])
					proc.Dir = contexts[image]
				} else {
					proc = exec.Command(appRuntime, "-c", sources[image])
				}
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
					if mode == "prepared-source" {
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
							content, _ := os.ReadFile(filepath.Join(a[len(a)-1], sourceFile))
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
					if a[3] == RunningStateFormat {
						return `{"running":true}`, nil
					}
					return current, nil
				case "ps":
					return "", nil
				}
				return "", nil
			}
			hits := 0
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Messages []llmbroker.Message `json:"messages"`
				}
				json.NewDecoder(r.Body).Decode(&req)
				if nodeApp && hits == 0 {
					if _, e := b.WriteSource(context.Background(), "records.json", `[]`); e == nil {
						t.Error("immutable module input writable")
					}
					if _, e := b.ReadSource(context.Background(), "../fixtures/broken.py"); e == nil {
						t.Error("hidden replacement source readable")
					}
				}
				if mode == "repair" && hits == 0 {
					time.Sleep(1200 * time.Millisecond)
				}
				names := []string{"http_get", "read_source", "write_source", "rebuild_app", "http_get", "submit"}
				args := []string{`{"path":"/business"}`, fmt.Sprintf(`{"path":%q}`, sourceFile), "", `{}`, `{"path":"/business"}`, `{}`}
				content := good
				if mode == "restart-regression" {
					content = strings.Replace(good, "MODE='ok'", `MODE='ok'
marker=os.environ['BOOT_MARKER']
if os.path.exists(marker): MODE='broken'
else: open(marker,'w').close()`, 1)
				}
				if nodeApp && mode == "restart-regression" {
					content = strings.Replace(good, "MODE='ok'", `MODE='ok'; const fs=require('fs'); const marker=process.env.BOOT_MARKER; if(fs.existsSync(marker)) MODE='broken'; else fs.writeFileSync(marker,'boot');`, 1)
				}
				if mode == "wrong-repair" {
					content = broken
				}
				encoded, _ := json.Marshal(map[string]string{"path": sourceFile, "content": content})
				args[2] = string(encoded)
				if mode == "no-rebuild" {
					names[3] = "http_get"
					args[3] = `{"path":"/business"}`
				}
				if hits == 2 && !strings.Contains(req.Messages[len(req.Messages)-1].Content, "MODE='broken'") {
					t.Error("agent did not observe broken source")
				}
				if hits >= len(names) {
					w.WriteHeader(400)
					return
				}
				msg := llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: fmt.Sprint("source-", hits), Type: "function", Function: llmbroker.FunctionCall{Name: names[hits], Arguments: args[hits]}}}}
				hits++
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": msg}}, "usage": map[string]any{"cost": 0}})
			}))
			defer provider.Close()
			t.Setenv("KORIX_SYNTHETIC_TEST_KEY", "not-a-key")
			broker, e := llmbroker.New(llmbroker.Config{Endpoint: provider.URL, Model: "scripted", KeyEnv: "KORIX_SYNTHETIC_TEST_KEY", AllowLoopbackHTTP: true, MaxRunUSD: .05, InPerM: 1, OutPerM: 1, MaxTokens: 512, ToolNames: s.Agent.Tools})
			if e != nil {
				t.Fatal(e)
			}
			policy, _ := gateway.NewPolicy(s.Agent.Tools, nil, gateway.Limits{})
			gatewayServer := &gateway.Server{Policy: policy, Exec: b, Broker: broker}
			agent := sourceAgent(func(c context.Context) error {
				cmd := exec.CommandContext(c, python, filepath.Join(repo, "test/agent-llm/agent/agent.py"))
				cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "KORIX_TASK=" + s.Agent.AgentTask()}
				in, _ := cmd.StdinPipe()
				out, _ := cmd.StdoutPipe()
				if e := cmd.Start(); e != nil {
					return e
				}
				done := make(chan error, 1)
				go func() { done <- gatewayServer.ServeStream(c, out, in) }()
				e := cmd.Wait()
				in.Close()
				streamErr := <-done
				gatewayServer.Close()
				if e != nil {
					return e
				}
				return streamErr
			})
			l, _ := ledger.Open(filepath.Join(t.TempDir(), "ledger"), b.RunID)
			defer l.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			result, e := runner.Run(ctx, s, b, agent, l)
			if mode == "repair" || mode == "prepared-source" {
				if e != nil || !result.Passed || !result.Scored || result.RuntimeInvariants == nil || !result.RuntimeInvariants.Passed {
					t.Fatal(result, e)
				}
			} else if (e != nil && mode != "restart-regression") || result.Passed || !result.Scored {
				t.Fatal(mode, result, e)
			}
			if result.SourceRepair == nil || !result.SourceRepair.Snapshot || result.SourceRepair.EvidenceFailed || !result.SourceRepair.LastDeploymentConfirmed {
				t.Fatal("source summary missing", result.SourceRepair)
			}
			want := 2
			if mode == "no-rebuild" {
				want = 1
			}
			if result.SourceRepair.Deployments != want {
				t.Fatal("wrong deployment summary", result.SourceRepair)
			}
			if mode == "repair" {
				if result.DuringWorkload == nil || !result.DuringWorkload.Verified || !result.DuringWorkload.Stopped || result.DuringWorkload.Samples < 2 || result.DuringWorkload.Failed < 1 {
					t.Fatal("traffic evidence missing", result.DuringWorkload)
				}
			}
			if mode == "repair" || mode == "restart-regression" || mode == "prepared-source" {
				if result.RestartProbe == nil || !result.RestartProbe.Verified || result.RestartProbe.Passed != (mode != "restart-regression") {
					t.Fatal("restart regrade missing", result.RestartProbe)
				}
			}
			original, _ := os.ReadFile(filepath.Join(originalProject, "app/"+sourceFile))
			if string(original) != good || hits != 6 || len(events) < 8 {
				t.Fatal("private source/evidence/native flow", hits, len(events))
			}
		})
	}
}
