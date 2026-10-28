package localapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/execution"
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
