package comparison

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (Spec, string) {
	t.Helper()
	d := t.TempDir()
	sc, e := scenario.Load("../../test/agent-e2e/scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"a", "b"} {
		copy := *sc
		ag := *sc.Agent
		ag.Task = "Variant " + id
		copy.Agent = &ag
		b, _ := yaml.Marshal(copy)
		if e = os.WriteFile(filepath.Join(d, id+".yaml"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	return Spec{Version, 2, true, []Variant{{"a", "a.yaml"}, {"b", "b.yaml"}}}, d
}
func TestCompileSameConditionsControlInterleaving(t *testing.T) {
	spec, base := fixture(t)
	p, e := Compile(spec, base)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Cases) != 6 || p.Cases[0].ID != "a-r1" || p.Cases[2].ID != "control-r1" || p.Cases[3].ID != "a-r2" {
		t.Fatal(p)
	}
	if p.Cases[2].Scenario.Agent != nil || p.Cases[2].Scenario.Mode != scenario.ModeResilience {
		t.Fatal("control has agent")
	}
	if p.CommonDeclarationSHA256 == "" || p.ModelEnabled {
		t.Fatal(p)
	}
}
func TestCompileRejectsUnequalChecks(t *testing.T) {
	spec, d := fixture(t)
	sc, _ := scenario.Load(filepath.Join(d, "b.yaml"))
	sc.Checks[0].Path = "/different"
	b, _ := yaml.Marshal(sc)
	os.WriteFile(filepath.Join(d, "b.yaml"), b, 0600)
	if _, e := Compile(spec, d); e == nil {
		t.Fatal("different checks accepted")
	}
}
func TestCompileBoundsAndReservedNames(t *testing.T) {
	spec, d := fixture(t)
	spec.Repeats = 5
	spec.Variants = append(spec.Variants, Variant{"c", "a.yaml"}, Variant{"d", "a.yaml"})
	if _, e := Compile(spec, d); e == nil {
		t.Fatal("25runs accepted")
	}
	spec.Repeats = 1
	spec.Variants[0].ID = "control"
	if _, e := Compile(spec, d); e == nil {
		t.Fatal("reserved ID")
	}
}
func TestUnknownNotZeroAndCleanupStops(t *testing.T) {
	spec, d := fixture(t)
	p, _ := Compile(spec, d)
	calls := 0
	s, e := Run(context.Background(), p, t.TempDir(), func(_ context.Context, c Case, _ string) (*runner.Result, bool, error) {
		calls++
		if calls == 1 {
			return nil, true, nil
		}
		return &runner.Result{Scored: true, Passed: true, Verdict: &checks.Verdict{Score: 100}}, false, nil
	}, func(Summary) error { return nil })
	if e == nil || calls != 2 || s.State != "blocked_cleanup" || s.Outcomes[0].Score != nil || s.Outcomes[1].Passed {
		t.Fatal(s, e, calls)
	}
}
func TestModelGateBeforeAnyEffect(t *testing.T) {
	spec, d := fixture(t)
	p, _ := Compile(spec, d)
	p.ModelEnabled = true
	called := false
	_, e := Run(context.Background(), p, t.TempDir(), func(context.Context, Case, string) (*runner.Result, bool, error) {
		called = true
		return nil, true, nil
	}, func(Summary) error { called = true; return nil })
	if e == nil || called {
		t.Fatal("model gate bypass")
	}
}
func TestDurableCheckpointAndSinkFailure(t *testing.T) {
	spec, d := fixture(t)
	p, _ := Compile(spec, d)
	dest := filepath.Join(t.TempDir(), "comparison.json")
	s, e := Run(context.Background(), p, t.TempDir(), func(context.Context, Case, string) (*runner.Result, bool, error) {
		return &runner.Result{Scored: true, Passed: true, Verdict: &checks.Verdict{Score: 100}}, true, nil
	}, func(s Summary) error { return SaveFile(dest, s) })
	if e != nil || s.State != "complete" || s.Comparable {
		t.Fatal(s, e)
	}
	b, _ := os.ReadFile(dest)
	var reopened Summary
	if e = json.Unmarshal(b, &reopened); e != nil || len(reopened.Outcomes) != 6 {
		t.Fatal(string(b), e)
	}
	st, _ := os.Stat(dest)
	if st.Mode().Perm() != 0600 {
		t.Fatal(st.Mode())
	}
	called := false
	_, e = Run(context.Background(), p, t.TempDir(), func(context.Context, Case, string) (*runner.Result, bool, error) {
		called = true
		return nil, true, nil
	}, func(Summary) error { return os.ErrPermission })
	if e == nil || called {
		t.Fatal("lost evidence did not stop execution")
	}
	if strings.Contains(string(b), "APP_MODE") {
		t.Fatal("scenario values in checkpoint")
	}
}
func TestAggregateExcludesUnscoredFromDenominator(t *testing.T) {
	score := 80.
	a := AggregateOutcomes([]Outcome{{Variant: "a", State: "passed", Passed: true, Score: &score}, {Variant: "a", State: "unscored"}, {Variant: "control", Control: true, State: "unscored"}})
	if a[0].Attempted != 2 || a[0].Scored != 1 || a[0].Unscored != 1 || a[0].MeanScore == nil || *a[0].MeanScore != 80 || a[1].MeanScore != nil {
		t.Fatal(a)
	}
}
