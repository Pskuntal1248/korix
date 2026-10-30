package repoinfer

import (
	"errors"
	"fmt"
	"sort"

	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
)

// OnboardingAnswers carries the operator's decisions for anything inference
// could not prove from the repository. Inference never invents these; an
// empty answer for an unresolved blocking question is an error, not a guess.
type OnboardingAnswers struct {
	// Context is the build context path relative to the project root the
	// operator runs Korix against (for example "app").
	Context string
	// Name is the operator-chosen onboarding profile name.
	Name string
	// Port is the operator-confirmed container port. Required when the
	// proposal has no certain port (for example a Dockerfile without EXPOSE).
	Port int
	// ReadinessPath overrides an uncertain inferred readiness path.
	ReadinessPath string
	// Editable declares which inferred source inputs the agent may modify.
	// Every entry must be one of the inferred inputs.
	Editable []string
	// WritablePaths declares the paths the app may write under a
	// read-only root; operator-authored, overrides detection when set.
	WritablePaths []string
}

// RemainingOperatorFields lists the experiment sections a translated profile
// still needs before onboarding.Compile accepts it: incident/symptom binding,
// the agent definition, independent business checks and preservation checks.
// Inference derives the APP setup only; it cannot author an experiment.
var RemainingOperatorFields = []string{"incident", "agent", "checks", "preserve", "limits"}

// OnboardingProfile translates a confirmed inference proposal into the
// application-facing part of an onboarding profile. It refuses unresolved
// blocking questions instead of guessing, and it never fills the experiment
// sections: those stay operator-authored and Compile rejects the profile
// until they are present.
func (p Proposal) OnboardingProfile(a OnboardingAnswers) (onboarding.Profile, error) {
	var prof onboarding.Profile
	if a.Context == "" || a.Name == "" {
		return prof, errors.New("build context and profile name are operator decisions, not inferred")
	}
	port, readiness, err := p.resolveAppBasics(a.Port, a.ReadinessPath)
	if err != nil {
		return prof, err
	}
	inputs := append([]string(nil), p.Files...)
	sort.Strings(inputs)
	set := map[string]bool{}
	for _, f := range inputs {
		set[f] = true
	}
	editable := append([]string(nil), a.Editable...)
	sort.Strings(editable)
	for _, f := range editable {
		if !set[f] {
			return prof, fmt.Errorf("editable path %q is not an inferred app input", f)
		}
	}
	prof.APIVersion = onboarding.Version
	prof.Name = a.Name
	build := &scenario.Build{Context: a.Context, Port: port}
	if p.ExistingDockerfile != "" && p.ExistingDockerfile != "Dockerfile" {
		// scenario.Build treats an empty Dockerfile as the default
		// "Dockerfile"; only record an inspected non-default name.
		build.Dockerfile = p.ExistingDockerfile
	}
	writable := append([]string(nil), p.WritablePaths...)
	if len(a.WritablePaths) > 0 {
		// Operator-declared writable paths win over detection: only the
		// operator can confirm the app's real write set.
		writable = append([]string(nil), a.WritablePaths...)
	}
	prof.Single = &onboarding.Single{
		Build:         build,
		Health:        scenario.Health{Path: readiness},
		Source:        &sourcerepair.Config{Inputs: inputs, Editable: editable},
		WritablePaths: writable,
	}
	return prof, nil
}
