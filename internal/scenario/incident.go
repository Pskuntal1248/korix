package scenario

import (
	"fmt"
	"strings"
)

// IncidentRecipe is controller-owned provenance, never included in agent task.
// Recipes are intentionally authored code, not instructions scraped from posts.
type IncidentRecipe struct {
	ID           string   `json:"id"`
	Version      string   `json:"version"`
	Title        string   `json:"title"`
	SourceURL    string   `json:"source_url"`
	Fidelity     string   `json:"fidelity"`
	Requirements []string `json:"requirements"`
}

func IncidentCatalog() []IncidentRecipe {
	return []IncidentRecipe{{
		ID: "config-propagation-invalid", Version: "1",
		Title:        "Invalid configuration propagated to a serving application",
		SourceURL:    "https://blog.cloudflare.com/18-november-2025-outage/",
		Fidelity:     "Inspired mechanism only: invalid configuration makes a serving app fail; this env-variable recipe does not reproduce Cloudflare's ClickHouse permissions, feature-file growth, global distribution or proxy implementation.",
		Requirements: []string{"single image or Dockerfile app", "application consumes the named non-secret environment variable", "operator selects a value that breaks the expected application check", "fresh-container repair is valid; no persistent data or Compose"},
	}}
}

// ResolveIncident compiles a pinned, explicitly bound recipe to existing fault
// semantics. A fresh copy is returned; the caller's input is never changed.
// Compatibility is partly structural, then proven by baseline + confirmed
// injection + expected symptom in the runner. No arbitrary-app claim follows.
func (s *Scenario) ResolveIncident() (*Scenario, *IncidentRecipe, error) {
	if s.Mode != ModeIncidentLibrary {
		return s, nil, nil
	}
	if s.Incident == nil {
		return nil, nil, fmt.Errorf("incident.id is required")
	}
	i := s.Incident
	var recipe *IncidentRecipe
	for _, r := range IncidentCatalog() {
		if r.ID == i.ID {
			rr := r
			recipe = &rr
		}
	}
	if recipe == nil {
		return nil, nil, fmt.Errorf("unknown incident %q; inspect korix incidents", i.ID)
	}
	if i.Version != recipe.Version {
		return nil, nil, fmt.Errorf("incident.version must explicitly pin %q", recipe.Version)
	}
	if s.App.Compose != nil || s.App.Data != nil {
		return nil, nil, fmt.Errorf("incident %s supports only image/build apps without app.data; Compose/data adapters are not implemented", i.ID)
	}
	if i.Target != "app" {
		return nil, nil, fmt.Errorf("incident.target must be app for this single-container recipe")
	}
	if !envNameRe.MatchString(i.Key) || strings.TrimSpace(i.Value) == "" {
		return nil, nil, fmt.Errorf("incident.key must name an environment variable and incident.value must be a nonempty invalid configuration")
	}
	found := false
	for _, c := range s.Checks {
		if c.ID == i.ExpectedCheck {
			found = true
		}
	}
	if !found {
		return nil, nil, fmt.Errorf("incident.expectedCheck must name a hidden application check")
	}
	if s.Agent == nil {
		return nil, nil, fmt.Errorf("incident mode requires an agent")
	}
	for _, tool := range []string{"get_env", "set_env", "submit"} {
		ok := false
		for _, t := range s.Agent.Tools {
			if t == tool {
				ok = true
			}
		}
		if !ok {
			return nil, nil, fmt.Errorf("incident requires agent tool %s", tool)
		}
	}
	visible := false
	for _, k := range s.Agent.VisibleEnv {
		if k == i.Key {
			visible = true
		}
	}
	if !visible {
		return nil, nil, fmt.Errorf("incident.key must be explicitly listed in agent.visibleEnv; bind only non-secret configuration")
	}
	clone := *s
	clone.Mode = ModeCustomFault
	clone.Incident = nil
	clone.Faults = []Fault{{ID: "incident-config", Type: FaultConfigFailure, Target: i.Target, Expect: []string{i.ExpectedCheck}, Params: map[string]string{"source": "env", "key": i.Key, "value": i.Value}}}
	return &clone, recipe, nil
}
