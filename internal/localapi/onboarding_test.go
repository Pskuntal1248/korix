package localapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"go.yaml.in/yaml/v3"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnboardingRoutesRequireAuthenticationExplicitInputAndDurableRegistration(t *testing.T) {
	s := api(t)
	called := 0
	s.Onboarding = &Onboarding{Projects: []Project{{ID: "owned", Name: "Web"}}, Discover: func(context.Context, string) (any, error) { return map[string]any{"executed": false}, nil }, Register: func(_ context.Context, in OnboardRequest) (Registration, execution.Execute, error) {
		called++
		if in.ProjectID != "owned" {
			return Registration{}, nil, errors.New("PRIVATE/path")
		}
		return Registration{Experiment: Experiment{ID: "owned-id", Available: true}}, func(context.Context, string, string, execution.Emit) (json.RawMessage, error) { return nil, nil }, nil
	}}
	for _, path := range []string{"/v1/projects", "/v1/projects/owned/discovery", "/v1/onboarding"} {
		if w := req(s, "GET", path, "", "", ""); w.Code != 401 {
			t.Fatal(path, w.Code)
		}
	}
	for _, body := range []string{`{}`, `{"project_id":"owned","profile":{},"profile_yaml":"x"}`, `{"project_id":"owned","profile_yaml":"x","command":"sh"}`, `{"project_id":"owned","profile_yaml":"x"} {}`, `{"project_id":"owned","profile_yaml":""}`} {
		w := req(s, "POST", "/v1/onboarding", body, "Bearer test-token", "")
		if w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if called != 0 {
		t.Fatal("invalid input reached registration")
	}
	if w := req(s, "POST", "/v1/onboarding", `{"project_id":"other","profile_yaml":"x"}`, "Bearer test-token", ""); w.Code != 422 || strings.Contains(w.Body.String(), "PRIVATE") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := req(s, "POST", "/v1/onboarding", `{"project_id":"owned","profile_yaml":"x"}`, "Bearer test-token", ""); w.Code != 201 || s.Execute["owned-id"] == nil {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Exercise authenticated JSON transport and actual admission, not just a mock
// registration accepting an arbitrary profile. Runtime lifecycle is covered by
// joined native graph and existing shared runner/history tests separately.
func TestGraphSourceAuthenticatedJSONOnboarding(t *testing.T) {
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	sc, e := scenario.Load(filepath.Join(root, "test/multiservice/cpu-quota-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	sc.Agent.Tools = []string{"http_get", "read_source", "write_source", "rebuild_app", "llm", "submit"}
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: "graph-source-api", Compose: sc.App.Compose.File, Primary: sc.App.Compose.Service, Source: &sourcerepair.Config{Service: "db", Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}, Incident: scenario.Incident{ID: "source-behavior-regression", Version: "2", Target: "db", Key: "app.py", Value: "test/multiservice/tcp-db/app.py", ExpectedCheck: "up"}, Agent: sc.Agent, Checks: sc.Checks, Preserve: sc.Preserve, Data: sc.App.Data, Restart: []string{"db"}, Limits: sc.Limits}
	// Use authored YAML field names and duration strings, the public JSON contract.
	y, e := yaml.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var fields any
	if e = yaml.Unmarshal(y, &fields); e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(fields)
	if e != nil {
		t.Fatal(e)
	}
	s := api(t)
	s.Onboarding = &Onboarding{Register: func(_ context.Context, in OnboardRequest) (Registration, execution.Execute, error) {
		pp, e := onboarding.ParseJSON(in.Profile)
		if e != nil {
			return Registration{}, nil, e
		}
		compiled, e := onboarding.Compile(pp, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
		if e != nil {
			t.Log(e)
			return Registration{}, nil, e
		}
		if compiled.Admission.Source == nil || compiled.Admission.Source.Config.Service != "db" {
			t.Fatal("lost fixed source target")
		}
		return Registration{Experiment: Experiment{ID: "graph-source", Available: true}}, func(context.Context, string, string, execution.Emit) (json.RawMessage, error) { return nil, nil }, nil
	}}
	body, _ := json.Marshal(map[string]any{"project_id": "owned", "profile": json.RawMessage(raw)})
	if w := req(s, "POST", "/v1/onboarding", string(body), "Bearer test-token", ""); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
}
