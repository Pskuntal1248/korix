// Package comparison coordinates bounded serial experiments on the shared
// single-run engine. It never calls a model or operates a runtime itself.
package comparison

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

const Version = "korix/comparison-v1alpha1"

var name = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type Spec struct {
	APIVersion string    `json:"api_version"`
	Repeats    int       `json:"repeats"`
	Control    bool      `json:"control"`
	Variants   []Variant `json:"variants"`
}
type Variant struct {
	ID       string `json:"id"`
	Scenario string `json:"scenario"`
}
type Case struct {
	ID       string             `json:"id"`
	Variant  string             `json:"variant"`
	Repeat   int                `json:"repeat"`
	Control  bool               `json:"control"`
	Scenario *scenario.Scenario `json:"-"`
}
type Plan struct {
	APIVersion              string   `json:"api_version"`
	CommonDeclarationSHA256 string   `json:"common_declaration_sha256"`
	Cases                   []Case   `json:"cases"`
	ModelEnabled            bool     `json:"model_enabled"`
	MissingEvidence         []string `json:"missing_evidence"`
}

func Load(path string) (Spec, error) {
	var s Spec
	f, e := os.Open(path)
	if e != nil {
		return s, e
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	d.DisallowUnknownFields()
	if e = d.Decode(&s); e != nil {
		return s, e
	}
	var x any
	if d.Decode(&x) != io.EOF {
		return s, errors.New("one comparison document required")
	}
	return s, nil
}

// Compile checks every variant before any runtime effect. Only the agent may
// differ. Metadata is omitted; app, faults, checks, limits and workload must
// match exactly. This hashes declarations, NOT actual source/images/data.
func Compile(s Spec, base string) (Plan, error) {
	p := Plan{APIVersion: Version, MissingEvidence: []string{"source/image/dataset identities not pinned; common declaration is not reproducibility proof", "model reasoning unverified; model-enabled execution requires separate authority"}}
	if s.APIVersion != Version || s.Repeats < 1 || s.Repeats > 5 || len(s.Variants) < 2 || len(s.Variants) > 5 {
		return p, errors.New("comparison needs matching version,2..5variants and1..5repeats")
	}
	n := len(s.Variants) * s.Repeats
	if s.Control {
		n += s.Repeats
	}
	if n > 20 {
		return p, errors.New("comparison exceeds20fresh runs")
	}
	seen := map[string]bool{}
	var common string
	var first *scenario.Scenario
	for _, v := range s.Variants {
		if !name.MatchString(v.ID) || v.ID == "control" || seen[v.ID] {
			return p, errors.New("unique bounded variant IDs required; control is reserved")
		}
		seen[v.ID] = true
		if v.Scenario == "" {
			return p, errors.New("variant scenario required")
		}
		path := v.Scenario
		if !filepath.IsAbs(path) {
			path = filepath.Join(base, path)
		}
		sc, e := scenario.Load(path)
		if e != nil {
			return p, e
		}
		if e = sc.Validate(); e != nil {
			return p, e
		}
		if sc.Mode != scenario.ModeCustomFault && sc.Mode != scenario.ModeIncidentLibrary {
			return p, errors.New("variant must be runnable custom_fault or incident_library")
		}
		if sc.Agent == nil {
			return p, errors.New("variant agent required")
		}
		if sc.Agent.LLM != nil {
			p.ModelEnabled = true
		}
		clean := *sc
		clean.Agent = nil
		clean.Metadata = scenario.Metadata{}
		// Public JSON intentionally omits hidden diagnosis expectations. Hash the
		// private YAML declaration so unequal ground truth cannot compare equal.
		b, e := yaml.Marshal(clean)
		if e != nil {
			return p, e
		}
		h := sha256.Sum256(b)
		digest := hex.EncodeToString(h[:])
		if common != "" && common != digest {
			return p, errors.New("variants differ outside agent/metadata; cannot compare different app/fault/check conditions")
		}
		common = digest
		if first == nil {
			first = sc
		}
		for i := 1; i <= s.Repeats; i++ {
			p.Cases = append(p.Cases, Case{fmt.Sprintf("%s-r%d", v.ID, i), v.ID, i, false, sc})
		}
	}
	if s.Control {
		resolved, _, e := first.ResolveIncident()
		if e != nil {
			return p, e
		}
		control := *resolved
		control.Mode = scenario.ModeResilience
		control.Agent = nil
		control.Diagnosis = nil // a no-agent control cannot submit a diagnosis
		control.Incident = nil
		control.Benchmark = nil
		if e = control.Validate(); e != nil {
			return p, e
		}
		for i := 1; i <= s.Repeats; i++ {
			p.Cases = append(p.Cases, Case{fmt.Sprintf("control-r%d", i), "control", i, true, &control})
		}
	}
	// Interleave by repeat so variants do not each occupy a separate time block.
	ordered := make([]Case, 0, len(p.Cases))
	for i := 1; i <= s.Repeats; i++ {
		for _, c := range p.Cases {
			if c.Repeat == i {
				ordered = append(ordered, c)
			}
		}
	}
	p.Cases = ordered
	p.CommonDeclarationSHA256 = common
	return p, nil
}

type Outcome struct {
	CaseID  string   `json:"case_id"`
	Variant string   `json:"variant"`
	Repeat  int      `json:"repeat"`
	Control bool     `json:"control"`
	State   string   `json:"state"`
	Passed  bool     `json:"passed"`
	Score   *float64 `json:"score,omitempty"`
	Cleanup string   `json:"cleanup"`
}
type Aggregate struct {
	Variant   string   `json:"variant"`
	Control   bool     `json:"control"`
	Attempted int      `json:"attempted"`
	Scored    int      `json:"scored"`
	Passed    int      `json:"passed"`
	Unscored  int      `json:"unscored"`
	MeanScore *float64 `json:"mean_score,omitempty"`
}

func AggregateOutcomes(rows []Outcome) []Aggregate {
	m := map[string]*Aggregate{}
	sum := map[string]float64{}
	n := map[string]int{}
	for _, r := range rows {
		a := m[r.Variant]
		if a == nil {
			a = &Aggregate{Variant: r.Variant, Control: r.Control}
			m[r.Variant] = a
		}
		a.Attempted++
		if r.State == "passed" || r.State == "failed" {
			a.Scored++
			if r.Passed {
				a.Passed++
			}
			if r.Score != nil {
				sum[r.Variant] += *r.Score
				n[r.Variant]++
			}
		} else {
			a.Unscored++
		}
	}
	out := []Aggregate{}
	for id, a := range m {
		if n[id] > 0 {
			v := sum[id] / float64(n[id])
			a.MeanScore = &v
		}
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Variant < out[j].Variant })
	return out
}

type Summary struct {
	Plan            Plan        `json:"plan"`
	State           string      `json:"state"`
	Comparable      bool        `json:"comparable"`
	Outcomes        []Outcome   `json:"outcomes"`
	MissingEvidence []string    `json:"missing_evidence"`
	Aggregates      []Aggregate `json:"aggregates"`
}

// Execute must call the same run engine from a fresh independent deployment.
// It returns the original result plus observed teardown completion; a result
// alone cannot establish that the next deployment is safe to start.
type Execute func(context.Context, Case, string) (*runner.Result, bool, error)
type Save func(Summary) error

func Run(ctx context.Context, p Plan, dir string, execute Execute, save Save) (Summary, error) {
	s := Summary{Plan: p, State: "running", Comparable: false, MissingEvidence: p.MissingEvidence}
	if execute == nil || save == nil || len(p.Cases) == 0 {
		return s, errors.New("executor, durable sink and compiled cases required")
	}
	sink := save
	save = func(x Summary) error { x.Aggregates = AggregateOutcomes(x.Outcomes); return sink(x) }
	if p.ModelEnabled {
		return s, errors.New("model-enabled comparison execution disabled pending whole-comparison privacy/cost approval contract")
	}
	if e := save(s); e != nil {
		return s, e
	}
	for _, c := range p.Cases {
		if ctx.Err() != nil {
			s.State = "cancelled"
			return s, errors.Join(ctx.Err(), save(s))
		}
		o := Outcome{CaseID: c.ID, Variant: c.Variant, Repeat: c.Repeat, Control: c.Control, State: "running", Cleanup: "unknown"}
		s.Outcomes = append(s.Outcomes, o)
		if e := save(s); e != nil {
			return s, e
		}
		r, clean, e := execute(ctx, c, filepath.Join(dir, c.ID))
		o.State = "unscored"
		if clean {
			o.Cleanup = "complete"
		}
		if r != nil && r.Scored && clean && r.CleanupError == "" && e == nil {
			o.State = "failed"
			o.Passed = r.Passed
			if r.Passed {
				o.State = "passed"
			}
			if r.Verdict != nil {
				score := r.Verdict.Score
				o.Score = &score
			}
		}
		s.Outcomes[len(s.Outcomes)-1] = o
		if !clean || (r != nil && r.CleanupError != "") {
			s.State = "blocked_cleanup"
			return s, errors.Join(errors.New("comparison stopped: cleanup not confirmed; no next deployment"), e, save(s))
		}
		if ctx.Err() != nil {
			s.State = "cancelled"
			return s, errors.Join(ctx.Err(), save(s))
		}
		if e := save(s); e != nil {
			return s, e
		}
	}
	s.Aggregates = AggregateOutcomes(s.Outcomes)
	s.State = "complete"
	s.MissingEvidence = append(s.MissingEvidence, "no statistical ranking or confidence interval; unscored cases are never zero scores")
	return s, save(s)
}

// SaveFile uses a private fsynced atomic checkpoint. Existing incomplete
// comparisons are not automatically resumed or overwritten by the CLI.
func SaveFile(path string, s Summary) error {
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".comparison-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(append(b, '\n'))
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
