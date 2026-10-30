package runpolicy

import "errors"

// AgentSelection records product intent independently of runtime readiness and
// spend authority. No integration fallback is silently substituted for Stratus.
type AgentSelection struct {
	ID                    string `json:"id"`
	IntendedDefault       bool   `json:"intended_default"`
	IntegrationComplete   bool   `json:"integration_complete"`
	RunSelectable         bool   `json:"run_selectable"`
	ModelProviderSeparate bool   `json:"model_provider_separate"`
	Reason                string `json:"reason"`
}

const DefaultAgent = "stratus"

func AgentChoices() []AgentSelection {
	return []AgentSelection{
		{"stratus", true, true, true, true, "Source-led Docker adaptation implemented; explicit runtime config and financial authority required, user-host/provider acceptance unverified"},
		{"claudecode", false, true, true, true, "Configured official native route implemented and locally tested; explicit runtime config and financial authority required, user-host/provider acceptance unverified"},
		{"codex", false, false, false, true, "Explicit alternative; readiness must be validated for chosen client/version"},
		{"geminicli", false, false, false, true, "Explicit alternative; readiness must be validated for chosen client/version"},
		{"copilot", false, false, false, true, "Explicit alternative; readiness must be validated for chosen client/version"},
		{"opencode", false, false, false, true, "Explicit alternative; readiness must be validated for chosen client/version"},
	}
}

// ResolveAgent is preparation only. Implemented/selectable is not permission,
// host acceptance, model access or automatic launch.
func ResolveAgent(requested string) (AgentSelection, error) {
	if requested == "" {
		requested = DefaultAgent
	}
	for _, choice := range AgentChoices() {
		if choice.ID == requested {
			return choice, nil
		}
	}
	return AgentSelection{}, errors.New("explicit supported agent choice required; no silent fallback")
}
