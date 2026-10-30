package runpolicy

import (
	"github.com/Pskuntal1248/korix/internal/experiment"
	"math"
	"testing"
)

func fixture() Policy {
	return Policy{Scope: DeveloperTest, Identity: "test-one", Owner: "owner-one", Allowance: experiment.Budget{MaxUSD: .05, MaxCalls: 3, MaxTokens: 10000, MaxSteps: 100, MaxSeconds: 60}, ModelContextTokens: 200000, ModelMaxOutputTokens: 32000, ReplyTokens: 32000}
}
func TestTestGrantCannotBecomeProductPolicy(t *testing.T) {
	p := fixture()
	for _, bad := range []struct {
		s    Scope
		o, i string
	}{{OperatorRun, p.Owner, p.Identity}, {DeveloperTest, "other", p.Identity}, {DeveloperTest, p.Owner, "different-run"}} {
		if _, e := p.Admit(bad.s, bad.o, bad.i); e == nil {
			t.Fatal("crossed scope")
		}
	}
	b, e := p.Admit(p.Scope, p.Owner, p.Identity)
	if e != nil || b != p.Allowance {
		t.Fatal(e)
	}
	b.MaxUSD = 9
	if p.Allowance.MaxUSD != .05 {
		t.Fatal("mutated grant")
	}
}
func TestOperatorAllowanceNotDeveloperTinyDefault(t *testing.T) {
	p := fixture()
	p.Scope = OperatorRun
	p.Identity = "operator-run"
	p.Allowance.MaxUSD = 25
	p.Allowance.MaxCalls = 1000
	p.Allowance.MaxTokens = 10000000
	if _, e := p.Admit(OperatorRun, p.Owner, p.Identity); e != nil {
		t.Fatal(e)
	}
	if fixture().Allowance.MaxUSD != .05 {
		t.Fatal("test changed")
	}
	c := StratusControls()
	if c.DiagnosisToolSteps != 20 || c.MitigationAttempts != 10 || c.WrapperModelCallCap != 0 || c.Seconds != 1800 {
		t.Fatal(c)
	}
}
func TestNoImplicitUnlimitedOrUnverifiedContext(t *testing.T) {
	for _, f := range []func(*Policy){func(p *Policy) { p.Allowance.MaxUSD = math.Inf(1) }, func(p *Policy) { p.Allowance.MaxCalls = 0 }, func(p *Policy) { p.ReplyTokens = 32001 }, func(p *Policy) { p.ModelContextTokens = 32000 }, func(p *Policy) { p.Scope = "" }, func(p *Policy) { p.Owner = "" }} {
		p := fixture()
		f(&p)
		if p.Validate() == nil {
			t.Fatal("invalid accepted")
		}
	}
}
