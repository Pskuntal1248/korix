package repoinfer

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Candidates is the repo-to-experiment derivation: experiment ingredients
// proposed from discovered repository evidence. Every entry is a CANDIDATE:
// it carries its source evidence and is never an admission, a proven
// business operation, or a validated setup. The admission chain still
// requires the scored measured profile; these candidates only replace blank
// operator-authored fields with evidence-backed options to confirm.
type Candidates struct {
	APIVersion string             `json:"api_version"`
	Routes     []RouteCandidate   `json:"routes,omitempty"`
	Checks     []CheckCandidate   `json:"check_candidates,omitempty"`
	Workload   *WorkloadCandidate `json:"workload_candidate,omitempty"`
	Faults     []FaultTrait       `json:"fault_candidates,omitempty"`
	Agent      *AgentCandidate    `json:"agent_candidate,omitempty"`
	Questions  []Question         `json:"questions,omitempty"`
	Limits     []string           `json:"limits"`
}

// RouteCandidate is one HTTP route discovered in bounded source text.
type RouteCandidate struct {
	Path    string   `json:"path"`
	Methods []string `json:"methods"`
	Source  string   `json:"source"` // file:line evidence
}

// CheckCandidate proposes one discovered GET route as an HTTP check. It is
// not a proven business operation: the owner confirms which route (if any)
// exercises the real business path, and the admitted baseline proves it.
type CheckCandidate struct {
	Route    string   `json:"route"`
	Evidence []string `json:"evidence"`
}

// WorkloadCandidate proposes a conservative workload over the discovered
// check-candidate routes.
type WorkloadCandidate struct {
	Description string   `json:"description"`
	Routes      []string `json:"routes"`
}

// AgentCandidate proposes the agent runtime family matching the detected
// stack; capability bounds remain operator-declared until measured.
type AgentCandidate struct {
	Runtime  string   `json:"runtime"`
	Evidence []string `json:"evidence"`
}

// CandidatesVersion versions the candidates JSON schema.
const CandidatesVersion = "korix/experiment-candidates-v1alpha1"

var (
	reFlaskRouteFull = regexp.MustCompile(`@(\w+)\.(route|get|post|put|delete|patch)\(\s*["']([^"']*)["']([^)]*)\)`)
	reFlaskMethods   = regexp.MustCompile(`methods\s*=\s*\[([^\]]*)\]`)
	reDjangoPath     = regexp.MustCompile(`\bpath\(\s*["']([^"']*)["']`)
	reExpressRoute   = regexp.MustCompile(`\b(?:app|router)\.(get|post|put|delete|patch)\(\s*["']([^"']*)["']`)
	reFlaskBlueprint = regexp.MustCompile(`(\w+)\s*=\s*Blueprint\([^)]*?url_prefix\s*=\s*["']([^"']*)["']`)
	reRouteParam     = regexp.MustCompile(`[<{:]`)
)

// DeriveCandidates runs the same bounded repository scan as Propose and
// derives experiment candidates from the evidence. It never executes
// source, build or package commands.
func DeriveCandidates(ctx context.Context, root string) (Proposal, Candidates, error) {
	p, s, err := proposeWithScan(ctx, root)
	if err != nil {
		return p, Candidates{}, err
	}
	c := Candidates{APIVersion: CandidatesVersion}
	c.Routes = discoverRoutes(s)
	c.Faults = p.CompatibleFaults
	for _, r := range c.Routes {
		if !hasMethod(r.Methods, "GET") || reRouteParam.MatchString(r.Path) {
			continue
		}
		c.Checks = append(c.Checks, CheckCandidate{
			Route:    r.Path,
			Evidence: []string{r.Source + " (discovered GET route; NOT verified as a business operation)"},
		})
	}
	if len(c.Checks) > 0 {
		var routes []string
		for _, ch := range c.Checks {
			routes = append(routes, ch.Route)
		}
		c.Workload = &WorkloadCandidate{
			Description: "conservative candidate: exercise each discovered GET route once per iteration; correspondence to real user traffic is unverified and stated as such",
			Routes:      routes,
		}
	}
	if p.Stack != "" {
		runtime := p.Stack
		if i := strings.Index(runtime, "-"); i > 0 {
			runtime = runtime[:i]
		}
		ev := []string{"detected stack: " + p.Stack}
		if p.BaseImage != nil {
			ev = append(ev, p.BaseImage.Evidence...)
		}
		c.Agent = &AgentCandidate{Runtime: runtime, Evidence: ev}
	}
	if len(c.Checks) > 1 {
		opts := make([]string, 0, len(c.Checks))
		for _, ch := range c.Checks {
			opts = append(opts, ch.Route)
		}
		c.Questions = append(c.Questions, Question{
			ID: "business-check", Blocking: false, Options: opts,
			Ask: "Multiple GET routes discovered; which one exercises the real business operation? Confirmation is required before any scored admission uses it.",
		})
	}
	c.Limits = []string{
		"candidates are derived from bounded source text only; nothing executed, nothing verified at runtime",
		"a discovered GET route is not a proven business operation; owner confirmation plus an admitted baseline establish that",
		"fault candidates come from static traits; manifestation is established by the admitted baseline, not derivation",
		"candidates never feed admission directly: the scored measured profile binding remains the only admission path",
		"parameterized routes (path variables) are excluded from check candidates; they need concrete safe parameters from the owner",
	}
	return p, c, nil
}

func discoverRoutes(s *scan) []RouteCandidate {
	seen := map[string]bool{}
	var out []RouteCandidate
	add := func(path string, methods []string, source string) {
		key := path + " " + strings.Join(methods, ",")
		if path == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, RouteCandidate{Path: path, Methods: methods, Source: source})
	}
	names := make([]string, 0, len(s.content))
	for n := range s.content {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		isURLs := strings.HasSuffix(n, "urls.py")
		// Flask blueprints mount their routes under url_prefix; combine the
		// declared prefix with each blueprint route so candidates name the
		// mounted path the app actually serves.
		prefixes := map[string]string{}
		for _, bm := range reFlaskBlueprint.FindAllStringSubmatch(s.text(n), -1) {
			prefixes[bm[1]] = bm[2]
		}
		for i, line := range strings.Split(s.text(n), "\n") {
			src := fmt.Sprintf("%s:%d: %s", n, i+1, strings.TrimSpace(line))
			if m := reFlaskRouteFull.FindStringSubmatch(line); m != nil {
				if prefix, ok := prefixes[m[1]]; ok {
					m[3] = strings.TrimSuffix(prefix, "/") + "/" + strings.TrimPrefix(m[3], "/")
				}
				methods := []string{"GET"} // Flask/FastAPI default
				switch {
				case m[2] != "route":
					methods = []string{strings.ToUpper(m[2])}
				default:
					if mm := reFlaskMethods.FindStringSubmatch(m[4]); mm != nil {
						methods = parseMethodList(mm[1])
					}
				}
				add(m[3], methods, src)
			}
			if isURLs {
				if m := reDjangoPath.FindStringSubmatch(line); m != nil {
					add("/"+strings.TrimPrefix(m[1], "/"), []string{"GET"}, src+" (Django path; view methods not distinguished statically)")
				}
			}
			if m := reExpressRoute.FindStringSubmatch(line); m != nil {
				add(m[2], []string{strings.ToUpper(m[1])}, src)
			}
		}
	}
	return out
}

func parseMethodList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		m := strings.ToUpper(strings.Trim(strings.TrimSpace(part), `"'`))
		if m != "" {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		out = []string{"GET"}
	}
	return out
}

func hasMethod(methods []string, want string) bool {
	for _, m := range methods {
		if m == want {
			return true
		}
	}
	return false
}
