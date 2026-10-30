package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// The approved-model launcher must register through the owned onboarding
// route and run the returned experiment ID. The retired static experiments[]
// route skips grant match/apply, the single-use claim and the provider key
// preflight. These tests pin the owned-path behavior through the real HTTP
// handlers. No Docker, provider call or credential is used: the key preflight
// must fail closed before any engine effect.
func TestPaidRunOwnedPathFailsClosedWithoutKeyOrClaim(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "")
	root := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		if e := os.Mkdir(filepath.Join(root, d), 0700); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.WriteFile(filepath.Join(root, "app/Dockerfile"), []byte("FROM scratch\n"), 0600); e != nil {
		t.Fatal(e)
	}
	history := t.TempDir()
	// The pre-claim model/tool compat preflight reads the provider catalog;
	// point it at a local fake so the test never touches the network.
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"openai/gpt-4o-mini","supported_parameters":["tools"]}]}`))
	}))
	defer catalog.Close()
	oldCatalog := openRouterModelsURL
	openRouterModelsURL = catalog.URL
	defer func() { openRouterModelsURL = oldCatalog }()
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
	parsed := parseS(t, agentYAML)
	profile := onboarding.Profile{APIVersion: onboarding.Version, Name: "paid-owned", Single: &onboarding.Single{Build: parsed.App.Build, Health: parsed.App.Health}, Incident: scenario.Incident{ID: "config-propagation-invalid", Version: "1", Target: "app", Key: "APP_MODE", Value: "broken", ExpectedCheck: "up"}, Agent: parsed.Agent, Checks: append(parsed.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: parsed.Limits}
	digest, e := modelProfileSHA(profile)
	if e != nil {
		t.Fatal(e)
	}
	grant := &modelApproval{ID: "flaskr-repair-01", ProjectID: "p-flaskr", ProfileSHA256: digest, ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339), EnvFile: filepath.Join(t.TempDir(), "absent-key-file"), Model: "openai/gpt-4o-mini", Provider: "openai", MaxCalls: 10, MaxTokens: 4096, InPricePerM: 0.15, OutPricePerM: 0.6, MaxRunUSD: 0.05}
	project := serverProject{ID: "p-flaskr", Name: "flaskr", Project: root, ModelApproval: grant}
	if e = configureOnboarding(api, []serverProject{project}, history); e != nil {
		t.Fatal(e)
	}
	n := 0
	request := func(method, path string, v any) *httptest.ResponseRecorder {
		var body []byte
		if v != nil {
			body, _ = json.Marshal(v)
		}
		n++
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(string(body)))
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("Idempotency-Key", path+string(rune('a'+n)))
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	// The static experiment ID from the retired launcher config is not available.
	if w := request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: "exp-flaskr-1"}); w.Code != 422 {
		t.Fatal("static experiment route still accepted", w.Code)
	}
	raw, e := yaml.Marshal(profile)
	if e != nil {
		t.Fatal(e)
	}
	// A profile that does not match the grant digest is refused at registration.
	tampered := strings.Replace(string(raw), "paid-owned", "paid-other", 1)
	if w := request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: "p-flaskr", ProfileYAML: tampered}); w.Code == 201 {
		t.Fatal("grant-mismatched profile registered")
	}
	// The exact grant-bound profile registers and returns an owned experiment.
	w := request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: "p-flaskr", ProfileYAML: string(raw)})
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var wire map[string]json.RawMessage
	if e = json.Unmarshal(w.Body.Bytes(), &wire); e != nil {
		t.Fatal(e)
	}
	var expField struct {
		ID string `json:"id"`
	}
	if e = json.Unmarshal(wire["experiment"], &expField); e != nil || !strings.HasPrefix(expField.ID, "owned-") {
		t.Fatal("response lacks experiment.id at the exact JSON path", e)
	}
	var reg localapi.Registration
	if e = json.Unmarshal(w.Body.Bytes(), &reg); e != nil || reg.Experiment.ID != expField.ID {
		t.Fatal(reg.Experiment.ID, e)
	}
	// Idempotent re-registration returns the same owned experiment.
	w = request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: "p-flaskr", ProfileYAML: string(raw)})
	var again localapi.Registration
	json.Unmarshal(w.Body.Bytes(), &again)
	if w.Code != 201 || !again.Reused || again.Experiment.ID != reg.Experiment.ID {
		t.Fatal("re-registration not idempotent", w.Code, w.Body.String())
	}
	// Starting the owned run claims the attempt, then the missing credential
	// fails the run closed before any engine effect (no Docker, no provider).
	w = request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: reg.Experiment.ID})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var run runstore.Record
	json.Unmarshal(w.Body.Bytes(), &run)
	if e = svc.Wait(context.Background()); e != nil {
		t.Fatal(e)
	}
	rec, e := st.Get(run.ID)
	if e != nil || rec.State != "unscored" || rec.Cleanup != "unknown" {
		t.Fatal("missing key did not fail closed before engine effects", rec, e)
	}
	// Grant application itself: the production apply+compile sequence the owned
	// route runs must wire the approved model, caps and provider, and add the
	// llm tool, with no browser-selected remnant.
	granted := profile
	grant.apply(&granted)
	compiled, e := onboarding.Compile(granted, root, "")
	if e != nil {
		t.Fatal(e)
	}
	agent := compiled.Scenario.Agent
	if agent == nil || agent.LLM == nil {
		t.Fatal("grant apply did not add the model configuration")
	}
	found := false
	for _, tool := range agent.Tools {
		if tool == "llm" {
			found = true
		}
	}
	if !found {
		t.Fatal("llm tool missing after grant apply", agent.Tools)
	}
	llm := agent.LLM
	if llm.Model != "openai/gpt-4o-mini" || llm.Provider != "openai" || llm.MaxCalls != 10 || llm.MaxTokens != 4096 || llm.MaxCostUSD != 0.05 || llm.Endpoint != "https://openrouter.ai/api/v1/chat/completions" || llm.KeyEnv != "OPENROUTER_API_KEY" {
		t.Fatal("compiled model wiring differs from the grant", llm)
	}
	// Non-billing validation (model/tool compat, key preflight) runs BEFORE
	// the claim: the missing credential failed the run without burning the
	// single-use attempt.
	claimPath := filepath.Join(history, ".model-attempts", "flaskr-repair-01.json")
	if _, e = os.Lstat(claimPath); e == nil {
		t.Fatal("attempt was claimed despite the key preflight failing")
	}
	// A second start fails the same way: still no claim, still no engine effect.
	w = request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: reg.Experiment.ID})
	if w.Code != 202 {
		t.Fatal("second start rejected at API", w.Code, w.Body.String())
	}
	var run2 runstore.Record
	json.Unmarshal(w.Body.Bytes(), &run2)
	if e = svc.Wait(context.Background()); e != nil {
		t.Fatal(e)
	}
	rec2, e := st.Get(run2.ID)
	if e != nil || rec2.State != "unscored" {
		t.Fatal("second start reached the engine", rec2, e)
	}
	entries, e := os.ReadDir(filepath.Join(history, ".model-attempts"))
	if e != nil && !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if e == nil && len(entries) != 0 {
		t.Fatal("approval claimed without a verified key", entries)
	}
}

// A granted model that the provider catalog says cannot call tools must be
// refused at start WITHOUT burning the attempt.
func TestPaidRunRefusesNonToolModelWithoutClaiming(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "")
	root := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		if e := os.Mkdir(filepath.Join(root, d), 0700); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.WriteFile(filepath.Join(root, "app/Dockerfile"), []byte("FROM scratch\n"), 0600); e != nil {
		t.Fatal(e)
	}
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
	// Catalog WITHOUT "tools" for the granted model.
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"openai/gpt-4o-mini","supported_parameters":["max_tokens"]}]}`))
	}))
	defer catalog.Close()
	oldCatalog := openRouterModelsURL
	openRouterModelsURL = catalog.URL
	defer func() { openRouterModelsURL = oldCatalog }()
	api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
	parsed := parseS(t, agentYAML)
	profile := onboarding.Profile{APIVersion: onboarding.Version, Name: "paid-owned", Single: &onboarding.Single{Build: parsed.App.Build, Health: parsed.App.Health}, Incident: scenario.Incident{ID: "config-propagation-invalid", Version: "1", Target: "app", Key: "APP_MODE", Value: "broken", ExpectedCheck: "up"}, Agent: parsed.Agent, Checks: append(parsed.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: parsed.Limits}
	digest, e := modelProfileSHA(profile)
	if e != nil {
		t.Fatal(e)
	}
	grant := &modelApproval{ID: "flaskr-repair-01", ProjectID: "p-flaskr", ProfileSHA256: digest, ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339), EnvFile: filepath.Join(t.TempDir(), "absent-key-file"), Model: "openai/gpt-4o-mini", Provider: "openai", MaxCalls: 10, MaxTokens: 4096, InPricePerM: 0.15, OutPricePerM: 0.6, MaxRunUSD: 0.05}
	if e = configureOnboarding(api, []serverProject{{ID: "p-flaskr", Name: "flaskr", Project: root, ModelApproval: grant}}, history); e != nil {
		t.Fatal(e)
	}
	raw, e := yaml.Marshal(profile)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	request := func(method, path string, v any) *httptest.ResponseRecorder {
		var body []byte
		if v != nil {
			body, _ = json.Marshal(v)
		}
		n++
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(string(body)))
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("Idempotency-Key", path+string(rune('a'+n)))
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	w := request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: "p-flaskr", ProfileYAML: string(raw)})
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var reg localapi.Registration
	json.Unmarshal(w.Body.Bytes(), &reg)
	w = request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: reg.Experiment.ID})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var run runstore.Record
	json.Unmarshal(w.Body.Bytes(), &run)
	if e = svc.Wait(context.Background()); e != nil {
		t.Fatal(e)
	}
	rec, e := st.Get(run.ID)
	if e != nil || rec.State != "unscored" {
		t.Fatal("non-tool model did not fail closed", rec, e)
	}
	if _, e = os.Lstat(filepath.Join(history, ".model-attempts", "flaskr-repair-01.json")); e == nil {
		t.Fatal("attempt claimed for a model that cannot call tools")
	}
}

// The launcher script itself must route through owned onboarding: register
// first, then start the returned experiment, with no static experiments[]
// entry in the server config it writes, and the pinned-checkpoint guard
// excluding only the script and this test file.
func TestPaidRunLauncherRoutesThroughOwnedOnboarding(t *testing.T) {
	b, e := os.ReadFile("../../scripts/korix-paid-run.sh")
	if e != nil {
		t.Fatal(e)
	}
	s := string(b)
	if strings.Contains(s, `"experiments"`) || strings.Contains(s, "exp-flaskr-1") {
		t.Fatal("launcher retains the static experiment route")
	}
	onboard := strings.Index(s, `"/v1/onboarding"`)
	start := strings.Index(s, `"/v1/runs"`)
	if onboard < 0 || start < 0 || start < onboard {
		t.Fatal("launcher does not register before starting the run", onboard, start)
	}
	if !strings.Contains(s, `"project_id":"p-flaskr"`) || !strings.Contains(s, "profile_yaml") {
		t.Fatal("launcher does not bind the pinned profile to the project")
	}
	if !strings.Contains(s, `reg.get("experiment")`) {
		t.Fatal("launcher does not read the returned registration experiment")
	}
	if !strings.Contains(s, "registration") && !strings.Contains(s, "owned-") {
		t.Fatal("launcher does not require the returned owned experiment id")
	}
	if !strings.Contains(s, ":(exclude)scripts/korix-paid-run.sh") || !strings.Contains(s, ":(exclude)cmd/korix/paidrun_onboarding_test.go") {
		t.Fatal("checkpoint guard does not exclude exactly the launcher and this test")
	}
	if strings.Count(s, ":(exclude)") != 2 {
		t.Fatal("checkpoint guard excludes more than the launcher and this test")
	}
	// The served config must carry the operator grant under projects[].
	if !strings.Contains(s, `"model_approval"`) || !strings.Contains(s, `"projects"`) {
		t.Fatal("launcher no longer writes the operator grant")
	}
}
