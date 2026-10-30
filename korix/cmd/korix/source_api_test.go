package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"go.yaml.in/yaml/v3"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Registration/reload provenance contract. Runtime source execution has its own
// native test; this test does not claim Docker or model execution.
func TestSourceAPIRegistrationPinsReplacementAcrossReopen(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		os.Mkdir(filepath.Join(root, d), 0700)
	}
	for p, b := range map[string]string{"app/Dockerfile": "FROM scratch\n", "app/app.py": "healthy", "broken.py": "broken", "agent/Dockerfile": "FROM scratch\n"} {
		os.WriteFile(filepath.Join(root, p), []byte(b), 0600)
	}
	parsed := parseS(t, agentYAML)
	parsed.Agent.Tools = []string{"read_source", "write_source", "rebuild_app", "submit"}
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: "source-api", Single: &onboarding.Single{Build: parsed.App.Build, Health: parsed.App.Health, Source: &sourcerepair.Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}}, Incident: scenario.Incident{ID: "source-behavior-regression", Version: "1", Target: "app", Key: "app.py", Value: "broken.py", ExpectedCheck: "up"}, Agent: parsed.Agent, Checks: append(parsed.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: parsed.Limits}
	raw, _ := yaml.Marshal(p)
	history := t.TempDir()
	st, e := runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	svc, _ := execution.New(st)
	project := serverProject{ID: "source", Name: "Source", Project: root}
	makeAPI := func() *localapi.Server {
		api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
		if e := configureOnboarding(api, []serverProject{project}, history); e != nil {
			t.Fatal(e)
		}
		return api
	}
	api := makeAPI()
	input, _ := json.Marshal(localapi.OnboardRequest{ProjectID: project.ID, ProfileYAML: string(raw)})
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/v1/onboarding", strings.NewReader(string(input)))
	r.Header.Set("Authorization", "Bearer test")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var reg localapi.Registration
	json.Unmarshal(w.Body.Bytes(), &reg)
	if makeAPI().Execute[reg.Experiment.ID] == nil {
		t.Fatal("unchanged source registration failed reopen")
	}
	os.WriteFile(filepath.Join(root, "broken.py"), []byte("changed replacement"), 0600)
	if makeAPI().Execute[reg.Experiment.ID] != nil {
		t.Fatal("changed replacement silently restored")
	}
	_, e = api.Execute[reg.Experiment.ID](context.Background(), "run-source-stale", t.TempDir(), func(string, any) error { return nil })
	if e == nil {
		t.Fatal("stale replacement execution accepted")
	}
}

type sourceAPIBackend struct {
	*agentFake
	project, dir string
	plan         sourcerepair.Plan
	sink         func(sourcerepair.Event) error
	summary      sourcerepair.Summary
}

func (f *sourceAPIBackend) ConfigureSource(p sourcerepair.Plan, d string, s func(sourcerepair.Event) error) error {
	f.plan = p
	f.dir = d
	f.sink = s
	return nil
}
func (f *sourceAPIBackend) PinSourceFault(string) {}
func (f *sourceAPIBackend) Setup(c context.Context, s *scenario.Scenario) error {
	if e := sourcerepair.Materialize(c, filepath.Join(f.project, "app"), f.dir, f.plan); e != nil {
		return e
	}
	f.summary = sourcerepair.Summary{Configured: true, Snapshot: true}
	return f.sink(sourcerepair.Event{Stage: "snapshot", SourceSHA256: f.plan.SHA256})
}
func (f *sourceAPIBackend) Inject(c context.Context, fl scenario.Fault) (runner.Injection, error) {
	raw, e := os.ReadFile(filepath.Join(f.project, fl.Params["patch"]))
	if e != nil {
		return runner.Injection{}, e
	}
	if _, e = f.WriteSource(c, fl.Params["file"], string(raw)); e != nil {
		return runner.Injection{}, e
	}
	_, e = f.RebuildApp(c)
	return runner.Injection{FaultID: fl.ID, Applied: e == nil, Evidence: "simulated source image deployment"}, e
}
func (f *sourceAPIBackend) ReadSource(c context.Context, p string) (string, error) {
	b, e := sourcerepair.Read(f.dir, p)
	return string(b), e
}
func (f *sourceAPIBackend) WriteSource(c context.Context, p, v string) (string, error) {
	if !f.plan.Allows(p) {
		return "", fmt.Errorf("scope")
	}
	e := os.WriteFile(filepath.Join(f.dir, p), []byte(v), 0600)
	return "candidate edited", e
}
func (f *sourceAPIBackend) RebuildApp(c context.Context) (string, error) {
	b, e := os.ReadFile(filepath.Join(f.dir, "app.py"))
	if e != nil {
		return "", e
	}
	f.healthy.Store(string(b) == "healthy")
	f.summary.Builds++
	f.summary.Deployments++
	f.summary.LastDeploymentConfirmed = true
	e = f.sink(sourcerepair.Event{Stage: "repair_deployed", Sequence: f.summary.Builds})
	return "simulated deployment", e
}
func (f *sourceAPIBackend) SourceRepairSummary() *sourcerepair.Summary { return &f.summary }

// Joined authenticated API/shared-runner/history plumbing. App/backend build
// effects are simulated; separate native production-backend test owns semantics.
func TestSourceAPIStartResultExportAndReopen(t *testing.T)    { sourceAPILifecycle(t, false) }
func TestSourceAPIPreparedSourceRepairAndReopen(t *testing.T) { sourceAPILifecycle(t, true) }
func sourceAPILifecycle(t *testing.T, prepared bool) {
	for _, mode := range []string{"passed", "failed", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			for _, d := range []string{"app", "agent"} {
				os.Mkdir(filepath.Join(root, d), 0700)
			}
			for p, b := range map[string]string{"app/Dockerfile": "FROM scratch\n", "app/app.py": "healthy", "broken.py": "broken", "agent/Dockerfile": "FROM scratch\n"} {
				os.WriteFile(filepath.Join(root, p), []byte(b), 0600)
			}
			parsed := parseS(t, agentYAML)
			parsed.Agent.Tools = []string{"read_source", "write_source", "rebuild_app", "submit"}
			p := onboarding.Profile{APIVersion: onboarding.Version, Name: "source-api", Single: &onboarding.Single{Build: parsed.App.Build, Health: parsed.App.Health, Source: &sourcerepair.Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}}, Incident: scenario.Incident{ID: "source-behavior-regression", Version: "1", Target: "app", Key: "app.py", Value: "broken.py", ExpectedCheck: "up"}, Agent: parsed.Agent, Checks: append(parsed.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: parsed.Limits}
			if prepared {
				p.Incident.Value = "fixtures/broken.py"
				os.Remove(filepath.Join(root, "app/Dockerfile"))
				os.WriteFile(filepath.Join(root, "app.py"), []byte("healthy"), 0600)
				os.WriteFile(filepath.Join(root, "agent/agent.py"), []byte("scripted test peer"), 0600)
			}
			raw, _ := yaml.Marshal(p)
			history := t.TempDir()
			st, e := runstore.Open(history)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { st.Close() }()
			svc, _ := execution.New(st)
			project := serverProject{ID: "source", Name: "Source", Project: root}
			api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
			if e = configureOnboarding(api, []serverProject{project}, history); e != nil {
				t.Fatal(e)
			}
			request := func(method, path string, v any) *httptest.ResponseRecorder {
				b, _ := json.Marshal(v)
				r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(string(b)))
				r.Header.Set("Authorization", "Bearer test")
				r.Header.Set("Idempotency-Key", mode)
				w := httptest.NewRecorder()
				api.ServeHTTP(w, r)
				return w
			}
			input := localapi.OnboardRequest{ProjectID: project.ID, ProfileYAML: string(raw)}
			var preparedPlan sourceprep.Plan
			if prepared {
				spec := sourceprep.Spec{BaseImage: "python:3.12-slim", Files: []string{"app.py"}, FixtureFiles: []string{"broken.py"}, Command: []string{"python", "app.py"}, Port: 8080, AgentContext: "agent", AgentFiles: []string{"agent/Dockerfile", "agent/agent.py"}}
				w := request("POST", "/v1/source-plan", map[string]any{"project_id": project.ID, "source": spec})
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preparedPlan) != nil {
					t.Fatal("source plan", w.Code, w.Body.String())
				}
				input.Source = &spec
				if w = request("POST", "/v1/onboarding", input); w.Code != 422 {
					t.Fatal("unconfirmed source accepted", w.Code)
				}
				input.ConfirmSource = preparedPlan.Digest
			}
			w := request("POST", "/v1/onboarding", input)
			if w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			var reg localapi.Registration
			json.Unmarshal(w.Body.Bytes(), &reg)
			fb := &fakeBackend{}
			useFake(t, fb)
			fb.srv.Close()
			fb.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/unrelated" && !fb.healthy.Load() {
					w.WriteHeader(503)
				}
			}))
			f := &sourceAPIBackend{agentFake: &agentFake{fakeBackend: fb, env: map[string]string{}}, project: root}
			oldB, oldS, oldE := newAgentBackend, agentStart, agentExec
			defer func() { newAgentBackend, agentStart, agentExec = oldB, oldS, oldE }()
			newAgentBackend = func(_ string, project string) agentBackend { f.project = project; return f }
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
				content := "healthy"
				if mode == "failed" {
					content = "still broken"
				}
				requests := []gateway.Request{{Tool: "read_source", Args: map[string]string{"path": "app.py"}}, {Tool: "write_source", Args: map[string]string{"path": "app.py", "content": content}}, {Tool: "rebuild_app"}, {Tool: "submit"}}
				if python := os.Getenv("KORIX_NATIVE_PYTHON"); python != "" {
					b, _ := json.Marshal(requests)
					cmd := exec.CommandContext(c, python, "-c", `import json,sys
for q in json.loads(sys.argv[1]):
 print(json.dumps(q),flush=True)
 if not json.loads(sys.stdin.readline()).get('ok'): raise SystemExit(3)
`, string(b))
					cmd.Stdin = resR
					cmd.Stdout = reqW
					cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
					if e := cmd.Start(); e != nil {
						return nil, e
					}
					go func() { cmd.Wait(); reqW.Close() }()
				} else {
					go func() {
						scan := bufio.NewScanner(resR)
						for _, q := range requests {
							b, _ := json.Marshal(q)
							if _, e := reqW.Write(append(b, '\n')); e != nil {
								return
							}
							if !scan.Scan() {
								return
							}
						}
					}()
				}
				return proc, nil
			}
			agentExec = func(context.Context, ...string) (string, error) {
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
			json.Unmarshal(w.Body.Bytes(), &row)
			if mode == "cancelled" {
				select {
				case <-ready:
				case <-time.After(3 * time.Second):
					t.Fatal("agent did not start")
				}
				if w = request("POST", "/v1/runs/"+row.ID+"/cancel", nil); w.Code != 202 {
					t.Fatal(w.Code)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if e = svc.Wait(ctx); e != nil {
				t.Fatal(e)
			}
			record, e := st.Get(row.ID)
			if e != nil || record.State != mode || record.Cleanup != "complete" {
				t.Fatal(record, e)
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
				if w.Code != 200 || !strings.Contains(w.Body.String(), `"source_repair"`) || strings.Contains(w.Body.String(), "app.py") || strings.Contains(w.Body.String(), "healthy") || strings.Contains(w.Body.String(), "source_sha256") {
					t.Fatal(suffix, w.Code, w.Body.String())
				}
			}
			w = request("GET", "/v1/runs/"+row.ID+"/export", nil)
			var exp localapi.HistoryExport
			json.Unmarshal(w.Body.Bytes(), &exp)
			if !exp.Coverage.Terminal || !exp.Coverage.ResultAvailable || exp.Coverage.Cleanup != "complete" {
				t.Fatal(exp.Coverage)
			}
			var safe struct {
				Source *sourcerepair.Summary `json:"source_repair"`
			}
			json.Unmarshal(exp.Run.Result, &safe)
			want := 2
			if mode == "cancelled" {
				want = 1
			}
			if safe.Source == nil || !safe.Source.Configured || !safe.Source.Snapshot || safe.Source.Deployments != want || safe.Source.Builds != want || !safe.Source.LastDeploymentConfirmed || safe.Source.EvidenceFailed {
				t.Fatal("source summary lost across reopen", safe.Source)
			}
			if prepared {
				snapshot := filepath.Join(history, ".onboarding/.sources", preparedPlan.Digest)
				if e = sourceprep.VerifySnapshot(snapshot, preparedPlan); e != nil {
					t.Fatal("registration snapshot mutated", e)
				}
				os.WriteFile(filepath.Join(root, "app.py"), []byte("unconfirmed drift"), 0600)
				if w = request("POST", "/v1/onboarding", input); w.Code != 422 {
					t.Fatal("stale confirmation accepted", w.Code)
				}
			}
			original, _ := os.ReadFile(filepath.Join(root, "app/app.py"))
			if string(original) != "healthy" {
				t.Fatal("registration source mutated")
			}
		})
	}
}
