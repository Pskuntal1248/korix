package localapi

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"io"
	"net/http"
	"strings"
)

// Project identifiers resolve only through operator configuration. Browser
// requests never select host paths, runtime policies or build trust.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type OnboardRequest struct {
	ProjectID   string          `json:"project_id"`
	ProfileYAML string          `json:"profile_yaml,omitempty"`
	Profile     json.RawMessage `json:"profile,omitempty"`
}
type Registration struct {
	Experiment Experiment `json:"experiment"`
	Executed   bool       `json:"executed"`
	Reused     bool       `json:"reused"`
	Missing    []string   `json:"missing_evidence"`
}
type Onboarding struct {
	Projects []Project
	Discover func(context.Context, string) (any, error)
	Register func(context.Context, OnboardRequest) (Registration, execution.Execute, error)
}

func (s *Server) onboardRoute(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == "/v1/onboarding/schema" && r.Method == "GET" {
		write(w, 200, onboarding.ProfileSchema())
		return true
	}
	if r.URL.Path == "/v1/projects" && r.Method == "GET" {
		p := []Project{}
		if s.Onboarding != nil {
			p = s.Onboarding.Projects
		}
		write(w, 200, p)
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/v1/projects/") && strings.HasSuffix(r.URL.Path, "/discovery") && r.Method == "GET" {
		if s.Onboarding == nil || s.Onboarding.Discover == nil {
			fail(w, 422, "onboarding_unavailable", "owned-project onboarding not configured")
			return true
		}
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/projects/"), "/discovery")
		v, e := s.Onboarding.Discover(r.Context(), id)
		if e != nil {
			fail(w, 422, "discovery_rejected", "project unavailable or discovery incomplete; inspect local operator configuration")
		} else {
			write(w, 200, v)
		}
		return true
	}
	if r.URL.Path != "/v1/onboarding" || r.Method != "POST" {
		return false
	}
	if s.Onboarding == nil || s.Onboarding.Register == nil {
		fail(w, 422, "onboarding_unavailable", "owned-project onboarding not configured")
		return true
	}
	var in OnboardRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, (1<<20)+1))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&in); e != nil {
		fail(w, 400, "invalid_onboarding", "expected project_id and exactly one profile object or profile_yaml")
		return true
	}
	var extra any
	if dec.Decode(&extra) != io.EOF || in.ProjectID == "" || (in.ProfileYAML == "" && len(in.Profile) == 0) || (in.ProfileYAML != "" && len(in.Profile) > 0) {
		fail(w, 400, "invalid_onboarding", "one explicit project/profile binding required")
		return true
	}
	v, fn, e := s.Onboarding.Register(r.Context(), in)
	if e != nil || fn == nil {
		fail(w, 422, "onboarding_rejected", "profile not admitted; use supported app input, explicit pinned incident, agent, business and unrelated preservation checks; models remain disabled")
		return true
	}
	s.registryMu.Lock()
	if s.Execute == nil {
		s.Execute = map[string]execution.Execute{}
	}
	s.Execute[v.Experiment.ID] = fn
	found := false
	for i, x := range s.Experiments {
		if x.ID == v.Experiment.ID {
			s.Experiments[i] = v.Experiment
			found = true
		}
	}
	if !found {
		s.Experiments = append(s.Experiments, v.Experiment)
	}
	s.registryMu.Unlock()
	write(w, 201, v)
	return true
}
