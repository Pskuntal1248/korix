package main

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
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

func TestOwnedAppAPIRegisterRunReopenAndRejectChanges(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		os.Mkdir(filepath.Join(root, d), 0700)
	}
	os.WriteFile(filepath.Join(root, "app/Dockerfile"), []byte("FROM scratch\n"), 0600)
	history := t.TempDir()
	st, e := runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	svc, e := execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
	project := serverProject{ID: "owner-web", Name: "Owner web", Project: root}
	if e = configureOnboarding(api, []serverProject{project}, history); e != nil {
		t.Fatal(e)
	}
	request := func(method, path string, v any) *httptest.ResponseRecorder {
		var body []byte
		if v != nil {
			body, _ = json.Marshal(v)
		}
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(string(body)))
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("Idempotency-Key", path)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/v1/projects", nil); w.Code != 200 || strings.Contains(w.Body.String(), root) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("GET", "/v1/projects/owner-web/discovery", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "docker.build") || !strings.Contains(w.Body.String(), "required_owner_inputs") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("GET", "/v1/projects/unknown/discovery", nil); w.Code != 422 {
		t.Fatal(w.Code)
	}
	parsed := parseS(t, agentYAML)
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: "owned-api", Single: &onboarding.Single{Build: parsed.App.Build, Health: parsed.App.Health}, Incident: scenario.Incident{ID: "config-propagation-invalid", Version: "1", Target: "app", Key: "APP_MODE", Value: "broken", ExpectedCheck: "up"}, Agent: parsed.Agent, Checks: append(parsed.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: parsed.Limits}
	raw, _ := yaml.Marshal(p)
	var fields any
	if e = yaml.Unmarshal(raw, &fields); e != nil {
		t.Fatal(e)
	}
	structured, _ := json.Marshal(fields)
	input := localapi.OnboardRequest{ProjectID: project.ID, Profile: structured}
	w := request("POST", "/v1/onboarding", input)
	if w.Code != 201 || strings.Contains(w.Body.String(), "APP_MODE") || strings.Contains(w.Body.String(), root) {
		t.Fatal(w.Code, w.Body.String())
	}
	var registered localapi.Registration
	json.Unmarshal(w.Body.Bytes(), &registered)
	if registered.Executed || registered.Experiment.ID == "" {
		t.Fatal(registered)
	}
	w = request("POST", "/v1/onboarding", input)
	if !strings.Contains(w.Body.String(), `"reused":true`) {
		t.Fatal(w.Body.String())
	}
	w = request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: project.ID, ProfileYAML: string(raw)})
	var yamlReg localapi.Registration
	json.Unmarshal(w.Body.Bytes(), &yamlReg)
	if w.Code != 201 || !yamlReg.Reused || yamlReg.Experiment.ID != registered.Experiment.ID {
		t.Fatal("JSON/YAML binding differed", w.Code, w.Body.String())
	}
	if w = request("GET", "/v1/onboarding/schema", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"apiVersion"`) || !strings.Contains(w.Body.String(), `"visibleEnv"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	// Registration and discovery never deploy. The real shared CLI runner below
	// uses an authored scripted gateway peer and actual local HTTP, fake Docker.
	fb := &fakeBackend{}
	useFake(t, fb)
	fb.srv.Close()
	fb.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/unrelated" && !fb.healthy.Load() {
			w.WriteHeader(500)
		}
	}))
	af := &agentFake{fakeBackend: fb, env: map[string]string{"APP_MODE": "ok"}}
	oldB, oldS, oldE := newAgentBackend, agentStart, agentExec
	defer func() { newAgentBackend, agentStart, agentExec = oldB, oldS, oldE }()
	newAgentBackend = func(string, string) agentBackend { return af }
	var proc *pipeProc
	agentStart = func(c context.Context, a ...string) (dockercli.Proc, error) {
		reqR, reqW := io.Pipe()
		resR, resW := io.Pipe()
		proc = &pipeProc{in: resW, out: reqR, agentIn: resR, agentW: reqW, done: make(chan struct{})}

		if python := os.Getenv("KORIX_NATIVE_PYTHON"); python != "" {
			cmd := exec.CommandContext(c, python, "-c", `import json,sys
for name,args in [("get_env",{}),("set_env",{"key":"APP_MODE","value":"ok"}),("submit",{})]:
 print(json.dumps({"tool":name,"args":args}),flush=True)
 reply=json.loads(sys.stdin.readline())
 if not reply.get("ok"): raise SystemExit(3)
`)
			cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
			cmd.Stdin = resR
			cmd.Stdout = reqW
			if e := cmd.Start(); e != nil {
				return nil, e
			}
			go func() {
				_ = cmd.Wait() // gateway submit may terminate the agent as the normal host contract
				reqW.Close()
			}()
			return proc, nil
		}
		go func() {
			scan := bufio.NewScanner(resR)
			for _, q := range []gateway.Request{{Tool: "get_env"}, {Tool: "set_env", Args: map[string]string{"key": "APP_MODE", "value": "ok"}}, {Tool: "submit"}} {
				b, _ := json.Marshal(q)
				reqW.Write(append(b, '\n'))
				if !scan.Scan() {
					return
				}
			}
		}()
		return proc, nil
	}
	agentExec = func(context.Context, ...string) (string, error) {
		proc.once.Do(func() { proc.agentW.Close(); close(proc.done) })
		return "", nil
	}
	w = request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: registered.Experiment.ID})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var run runstore.Record
	json.Unmarshal(w.Body.Bytes(), &run)
	if e = svc.Wait(context.Background()); e != nil {
		t.Fatal(e)
	}
	record, e := st.Get(run.ID)
	if e != nil || record.State != "passed" || record.Cleanup != "complete" {
		t.Fatal(record, e)
	}
	st.Close()
	st, e = runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	svc, e = execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	api.Service = svc
	api.Experiments = nil
	api.Execute = map[string]execution.Execute{}
	if e = configureOnboarding(api, []serverProject{project}, history); e != nil {
		t.Fatal(e)
	}
	if api.Execute[registered.Experiment.ID] == nil {
		t.Fatal("registration not recovered")
	}
	for _, path := range []string{"/v1/runs/" + run.ID, "/v1/runs/" + run.ID + "/result", "/v1/runs/" + run.ID + "/events", "/v1/runs/" + run.ID + "/export"} {
		w = request("GET", path, nil)
		if w.Code != 200 || strings.Contains(w.Body.String(), "APP_MODE") {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	// No arbitrary host path, hidden provider or missing business binding becomes a run.
	for _, bad := range []any{map[string]any{"project_id": "unknown", "profile": input.Profile}, map[string]any{"project_id": project.ID, "profile_yaml": "bad"}, map[string]any{"project_id": project.ID, "profile": input.Profile, "project": "/tmp"}} {
		w = request("POST", "/v1/onboarding", bad)
		if w.Code == 201 {
			t.Fatal("accepted unsupported binding")
		}
	}
	p.Agent.LLM = &scenario.AgentLLM{Endpoint: "https://example.invalid", Model: "no-paid-call"}
	modelRaw, _ := yaml.Marshal(p)
	w = request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: project.ID, ProfileYAML: string(modelRaw)})
	if w.Code != 422 {
		t.Fatal(w.Code)
	}

	// Execute a second registered version that deliberately leaves the fault:
	// actual failed runs and healthy runs both survive service reopen.
	p.Agent.LLM = nil
	raw, _ = yaml.Marshal(p)
	failedYAML := strings.Replace(string(raw), "name: owned-api", "name: owned-failed", 1)
	failedInput := localapi.OnboardRequest{ProjectID: project.ID, ProfileYAML: failedYAML}
	w = request("POST", "/v1/onboarding", failedInput)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var failedReg localapi.Registration
	json.Unmarshal(w.Body.Bytes(), &failedReg)
	baseStart := agentStart
	agentStart = func(c context.Context, a ...string) (dockercli.Proc, error) {
		reqR, reqW := io.Pipe()
		resR, resW := io.Pipe()
		proc = &pipeProc{in: resW, out: reqR, agentIn: resR, agentW: reqW, done: make(chan struct{})}
		go func() {
			scan := bufio.NewScanner(resR)
			b, _ := json.Marshal(gateway.Request{Tool: "submit"})
			reqW.Write(append(b, '\n'))
			scan.Scan()
		}()
		return proc, nil
	}
	fb.healthy.Store(true)
	af.env = map[string]string{"APP_MODE": "ok"}
	fb.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/unrelated" && !fb.healthy.Load() {
			w.WriteHeader(500)
		}
	}))
	defer fb.srv.Close()
	failedFn := api.Execute[failedReg.Experiment.ID]
	failedRun, e := svc.Start(failedReg.Experiment.ID, "failed-second", failedFn)
	if e != nil {
		t.Fatal(e)
	}
	svc.Wait(context.Background())
	failedRec, e := st.Get(failedRun.ID)
	if e != nil || failedRec.State != "failed" || failedRec.Cleanup != "complete" {
		t.Fatal(failedRec, e)
	}
	agentStart = baseStart
	st.Close()
	st, e = runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	svc, e = execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	api.Service = svc
	w = request("GET", "/v1/runs/"+failedRun.ID+"/result", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"scored":true`) || !strings.Contains(w.Body.String(), `"passed":false`) {
		t.Fatal("failed attempt did not reopen", w.Code, w.Body.String())
	}

	w = request("GET", "/v1/runs/"+failedRun.ID+"/export", nil)
	var exported localapi.HistoryExport
	if e := json.Unmarshal(w.Body.Bytes(), &exported); e != nil || w.Code != 200 || exported.Run.State != "failed" || !exported.Coverage.Terminal || !exported.Coverage.ResultAvailable || exported.Coverage.Cleanup != "complete" || exported.Coverage.LastSequence == 0 || strings.Contains(w.Body.String(), "APP_MODE") {
		t.Fatal("failed export did not reopen", w.Code, w.Body.String(), e)
	}
	os.WriteFile(filepath.Join(root, "server.py"), []byte("print('owned source')\n"), 0600)
	os.WriteFile(filepath.Join(root, "agent/Dockerfile"), []byte("FROM python:3.12-slim\n"), 0600)
	os.WriteFile(filepath.Join(root, "agent/agent.py"), []byte("print('selected agent')\n"), 0600)
	spec := sourceprep.Spec{BaseImage: "python:3.12-slim", Files: []string{"server.py"}, Command: []string{"python", "server.py"}, Port: 8080, AgentContext: "agent", AgentFiles: []string{"agent/Dockerfile", "agent/agent.py"}}
	w = request("POST", "/v1/source-plan", map[string]any{"project_id": project.ID, "source": spec})
	var sourcePlan sourceprep.Plan
	if e = json.Unmarshal(w.Body.Bytes(), &sourcePlan); w.Code != 200 || e != nil || sourcePlan.Digest == "" || sourcePlan.Executed {
		t.Fatal(w.Code, w.Body.String(), e)
	}
	p.Workload = &scenario.Workload{DuringRepair: true, MaxDuringSamples: 5, Samples: 2, Interval: scenario.Duration{Duration: time.Second}, Checks: []string{"up"}}
	p.Name = "owned-source"
	p.Single.Build = &scenario.Build{Context: "app", Port: 8080}
	p.Agent.Build.Context = "agent"
	raw, _ = yaml.Marshal(p)
	var sourceFields any
	yaml.Unmarshal(raw, &sourceFields)
	sourceJSON, _ := json.Marshal(sourceFields)
	sourceInput := localapi.OnboardRequest{ProjectID: project.ID, Profile: sourceJSON, Source: &spec}
	w = request("POST", "/v1/onboarding", sourceInput)
	if w.Code != 422 {
		t.Fatal("unconfirmed source accepted", w.Code)
	}
	sourceInput.ConfirmSource = sourcePlan.Digest
	w = request("POST", "/v1/onboarding", sourceInput)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var sourceReg localapi.Registration
	json.Unmarshal(w.Body.Bytes(), &sourceReg)
	fb.healthy.Store(true)
	af.env = map[string]string{"APP_MODE": "ok"}
	fb.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/unrelated" && !fb.healthy.Load() {
			w.WriteHeader(500)
		}
	}))
	defer fb.srv.Close()
	sourceRun, e := svc.Start(sourceReg.Experiment.ID, "source-run", api.Execute[sourceReg.Experiment.ID])
	if e != nil {
		t.Fatal(e)
	}
	svc.Wait(context.Background())
	sourceRec, e := st.Get(sourceRun.ID)
	if e != nil || sourceRec.State != "passed" || sourceRec.Cleanup != "complete" || !strings.Contains(string(sourceRec.Result), `"during_workload"`) {
		t.Fatal("source prepared run failed", sourceRec, e)
	}
	restoredSource := &localapi.Server{Execute: map[string]execution.Execute{}}
	if e = configureOnboarding(restoredSource, []serverProject{project}, history); e != nil || restoredSource.Execute[sourceReg.Experiment.ID] == nil {
		t.Fatal("source snapshot registration not reopened", e)
	}
	os.WriteFile(filepath.Join(root, "server.py"), []byte("changed unconfirmed source"), 0600)
	w = request("POST", "/v1/onboarding", sourceInput)
	if w.Code != 422 {
		t.Fatal("stale source digest accepted", w.Code)
	}
	// Changing operator config disables restored registrations, never silently
	// retargets them to a different root after a service restart.
	changed := project
	changed.Name = "changed operator binding"
	other := &localapi.Server{Execute: map[string]execution.Execute{}}
	if e = configureOnboarding(other, []serverProject{changed}, history); e != nil || other.Execute[registered.Experiment.ID] != nil {
		t.Fatal("stale config executable", e)
	}
}

func TestOwnedDiscoveryComposeCandidatesAndPersistentDeclarationPin(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "agent"), 0700)
	compose := `services:
  web:
    image: owned:web
    expose: [8080]
    x-korix-readiness: /health
`
	path := filepath.Join(root, "compose.yaml")
	os.WriteFile(path, []byte(compose), 0600)
	policy := filepath.Join(root, "policy.json")
	original, e := os.ReadFile("../../test/multiservice/runtime-policy.json")
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(policy, original, 0600)
	api := &localapi.Server{Execute: map[string]execution.Execute{}}
	history := t.TempDir()
	project := serverProject{ID: "web", Project: root, Policy: policy}
	if e = configureOnboarding(api, []serverProject{project}, history); e != nil {
		t.Fatal(e)
	}
	d, e := api.Onboarding.Discover(context.Background(), "web")
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(d)
	if !strings.Contains(string(b), `"admitted":true`) || !strings.Contains(string(b), `"id":"web"`) {
		t.Fatal(string(b))
	}
	parsed := parseS(t, agentYAML)
	profile := onboarding.Profile{APIVersion: onboarding.Version, Name: "owned-compose", Compose: "compose.yaml", Primary: "web", Incident: scenario.Incident{ID: "config-propagation-invalid", Version: "2", Target: "web", Key: "APP_MODE", Value: "broken", ExpectedCheck: "up"}, Agent: parsed.Agent, Checks: append(parsed.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: parsed.Limits}
	raw, _ := yaml.Marshal(profile)
	reg, fn, e := api.Onboarding.Register(context.Background(), localapi.OnboardRequest{ProjectID: "web", ProfileYAML: string(raw)})
	if e != nil || fn == nil {
		t.Fatal(reg, e)
	}
	os.WriteFile(path, []byte(compose+"# changed operator declaration\n"), 0600)
	if _, e = fn(context.Background(), "run-test-12345678", t.TempDir(), func(string, any) error { return nil }); e == nil {
		t.Fatal("changed input ran")
	}
	restored := &localapi.Server{Execute: map[string]execution.Execute{}}
	if e = configureOnboarding(restored, []serverProject{project}, history); e != nil || restored.Execute[reg.Experiment.ID] != nil {
		t.Fatal("declaration silently repinned after restart", e)
	}
	os.WriteFile(path, []byte("services:\n  web:\n    image: owned:web\n    privileged: true\n"), 0600)
	d, e = api.Onboarding.Discover(context.Background(), "web")
	b, _ = json.Marshal(d)
	if e != nil || !strings.Contains(string(b), `"admitted":false`) || strings.Contains(string(b), `"admitted":true`) {
		t.Fatal(string(b), e)
	}
}

func TestServerProjectConfigIsOperatorBoundAndRelative(t *testing.T) {
	base := t.TempDir()
	os.Mkdir(filepath.Join(base, "app"), 0700)
	path := filepath.Join(base, "server.json")
	os.WriteFile(path, []byte(`{"projects":[{"id":"web","name":"Web","project":"app"}]}`), 0600)
	c, e := loadServerConfig(path)
	if e != nil || len(c.Projects) != 1 || c.Projects[0].Project != filepath.Join(base, "app") {
		t.Fatal(c, e)
	}
	for _, body := range []string{`{"projects":[{"id":"web","project":"missing"}]}`, `{"projects":[{"id":"web","project":"app"},{"id":"web","project":"app"}]}`, `{"projects":[{"id":"../web","project":"app"}]}`} {
		os.WriteFile(path, []byte(body), 0600)
		if _, e = loadServerConfig(path); e == nil {
			t.Fatal("invalid operator project config", body)
		}
	}
}
