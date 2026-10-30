package plan

import (
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

func load(t *testing.T, f string) *scenario.Scenario {
	t.Helper()
	s, err := scenario.Load("../../examples/" + f)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func phases(p *Plan) string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, s.Phase)
	}
	return strings.Join(out, ",")
}

func TestPlans(t *testing.T) {
	p, err := Build(load(t, "custom-fault.yaml"))
	if err != nil || p.Runs != 1 || phases(p) != "setup,baseline,inject,manifest,fault-preservation,agent,grade,teardown" {
		t.Fatalf("%v %+v", err, p)
	}
	p, _ = Build(load(t, "benchmark.yaml"))
	if p.Runs != 6 || !strings.Contains(phases(p), "observe") {
		t.Fatalf("benchmark: 2 variants x 3 repeats = 6, control adds observe: %+v", p)
	}
	p, _ = Build(load(t, "resilience.yaml"))
	if p.Runs != 0 || strings.Contains(phases(p), "agent") {
		t.Fatalf("resilience has no agent: %+v", p)
	}
}

func TestInvalidScenarioNeverPlans(t *testing.T) {
	s := load(t, "custom-fault.yaml")
	s.Checks = nil
	if _, err := Build(s); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestFaultsOrderedByTime(t *testing.T) {
	s := load(t, "custom-fault.yaml")
	s.Faults = append(s.Faults, scenario.Fault{ID: "early", Type: scenario.FaultProcessKill, Target: "web", Params: map[string]string{"mode": "crash"}})
	p, err := Build(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Steps[2].Action, "early") {
		t.Fatalf("earliest fault should come first: %q", p.Steps[2].Action)
	}
}

func TestPlanShowsEffectiveDefaultMode(t *testing.T) {
	s := load(t, "resilience.yaml")
	s.Faults[0].Params = nil
	p, err := Build(s)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, st := range p.Steps {
		if st.Phase == PhaseInject && strings.Contains(st.Action, "mode=crash (default)") {
			found = true
		}
	}
	if !found {
		t.Fatalf("plan must show the effective default: %+v", p.Steps)
	}
}

func TestPlanShowsEffectiveFilesystemPolicy(t *testing.T) {
	s := &scenario.Scenario{}
	s.App.Image, s.App.Port = "nginx:1.27", 80
	if got := fsNote(s); !strings.Contains(got, "read-only, no writable paths") {
		t.Errorf("got %q", got)
	}
	s.App.WritablePaths = []string{"/var/cache/nginx", "/var/run"}
	if got := fsNote(s); !strings.Contains(got, "empty tmpfs: /var/cache/nginx, /var/run") {
		t.Errorf("got %q", got)
	}
}

func TestExplicitRestartBeforeTeardownAndAckBeforeFault(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/json-incident-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	p, e := Build(s)
	if e != nil {
		t.Fatal(e)
	}
	positions := map[string]int{}
	for i, step := range p.Steps {
		positions[step.Phase] = i
	}
	if positions["acknowledged-work"] >= positions[PhaseInject] || positions["restart-probe"] >= positions[PhaseTeardown] || positions[PhaseGrade] >= positions["restart-probe"] {
		t.Fatal(phases(p))
	}
}

func TestFaultTimeAcknowledgedPlan(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/ack-work-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	s.App.Data.Acknowledged.Timing = "after-fault"
	p, e := Build(s)
	if e != nil {
		t.Fatal(e)
	}
	want := "setup,baseline,inject,manifest,fault-preservation,fault-acknowledged-work,fault-work-preservation,agent,grade,grade,restart-probe,teardown"
	if phases(p) != want {
		t.Fatal(phases(p))
	}
}

func TestDuringRepairAcceptedWorkPlan(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/ack-work-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	s.App.Data.Acknowledged.Timing = "during-repair"
	p, e := Build(s)
	if e != nil {
		t.Fatal(e)
	}
	positions := map[string]int{}
	for i, step := range p.Steps {
		positions[step.Phase] = i
	}
	if positions["during-repair-acknowledged-work"] <= positions[PhaseFaultPreservation] || positions["during-repair-acknowledged-work"] >= positions[PhaseAgent] {
		t.Fatal(phases(p))
	}
	if _, ok := positions["acknowledged-work"]; ok {
		t.Fatal("also executes prefault writes")
	}
}

func TestStabilityPlanOccursAfterRestartBeforeTeardown(t *testing.T) {
	s := load(t, "custom-fault.yaml")
	s.RestartProbe = []string{"app"}
	s.Stability = &scenario.Stability{Samples: 2, Interval: scenario.Duration{Duration: time.Second}}
	s.Limits.Grade = scenario.Duration{Duration: 5 * time.Second}
	p, e := Build(s)
	if e != nil {
		t.Fatal(e)
	}
	stable, teardown, restart := -1, -1, -1
	for i, step := range p.Steps {
		if step.Phase == "restart-probe" {
			restart = i
		}
		if step.Phase == "repair-stability" {
			stable = i
		}
		if step.Phase == PhaseTeardown {
			teardown = i
		}
	}
	if stable < 0 || stable >= teardown || restart < 0 || restart >= stable {
		t.Fatal(p)
	}
}
