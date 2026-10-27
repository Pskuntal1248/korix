package runner

import (
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Selects preservation results from the same bounded stage evaluation, never
// re-probes after the phase and invents a second conflicting snapshot.
func preservationVerdict(s *scenario.Scenario, v checks.Verdict) checks.Verdict {
	selected := map[string]bool{}
	for _, id := range s.Preserve {
		selected[id] = true
	}
	out := checks.Verdict{Passed: true, Score: 100}
	passed, total := 0.0, 0.0
	for _, r := range v.Results {
		if selected[r.ID] {
			out.Results = append(out.Results, r)
			total += r.Weight
			if r.Passed {
				passed += r.Weight
			} else {
				out.Passed = false
			}
			if r.Reason == checks.ReasonInfra {
				out.Infra = append(out.Infra, r.Detail)
			}
		}
	}
	if len(out.Results) != len(selected) {
		out.Passed = false
		out.Infra = append(out.Infra, "preserved check missing from phase verdict")
	}
	if total > 0 {
		out.Score = passed / total * 100
	}
	return out
}
