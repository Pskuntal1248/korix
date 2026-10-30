// Package runpolicy separates operator product policy from developer test grants.
// It plans and validates explicit bounds; it neither grants spending authority
// nor opens a ledger. The caller must authenticate the owner and approval source.
package runpolicy

import (
	"errors"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"math"
	"strings"
)

type Scope string

const (
	DeveloperTest Scope = "developer-test"
	OperatorRun   Scope = "operator-run"
)

// Policy has no defaults: all wallet-bearing limits must come from the owner.
// Identity/Owner are opaque private controller identities, not agent input.
type Policy struct {
	Scope                                                 Scope
	Identity, Owner                                       string
	Allowance                                             experiment.Budget
	ModelContextTokens, ModelMaxOutputTokens, ReplyTokens int
}

type ClientControls struct {
	DiagnosisToolSteps, MitigationToolSteps, MitigationAttempts, Seconds int
	// Zero means the source imposes no wrapper-wide request cap. It is NOT an
	// unbounded allowance: Policy.Allowance still governs every actual request.
	WrapperModelCallCap int
}

func (p Policy) Validate() error {
	if p.Scope != DeveloperTest && p.Scope != OperatorRun {
		return errors.New("explicit test or operator scope required")
	}
	if strings.TrimSpace(p.Identity) == "" || len(p.Identity) > 128 || strings.TrimSpace(p.Owner) == "" || len(p.Owner) > 128 {
		return errors.New("private owner and separate run identity required")
	}
	b := p.Allowance
	if b.MaxUSD <= 0 || math.IsNaN(b.MaxUSD) || math.IsInf(b.MaxUSD, 0) || b.MaxCalls < 1 || b.MaxTokens < 1 || b.MaxSteps < 1 || b.MaxSeconds < 1 {
		return errors.New("explicit finite owner financial allowance required")
	}
	if p.ModelContextTokens < 2 || p.ModelContextTokens > 10000000 || p.ModelMaxOutputTokens > 10000000 || p.ModelMaxOutputTokens < 1 || p.ReplyTokens < 1 || p.ReplyTokens > p.ModelMaxOutputTokens || p.ReplyTokens >= p.ModelContextTokens {
		return errors.New("verified model context/output and explicit reply limit required")
	}
	return nil
}

// Admit applies the correct owner's policy without inheriting any developer
// test grant. It returns a copy only. Persisted-ledger creation and account
// authority must still be verified independently by the execution layer.
func (p Policy) Admit(scope Scope, owner, identity string) (experiment.Budget, error) {
	if e := p.Validate(); e != nil {
		return experiment.Budget{}, e
	}
	if p.Scope != scope || p.Owner != owner || p.Identity != identity {
		return experiment.Budget{}, errors.New("run owner, scope or identity does not match policy")
	}
	return p.Allowance, nil
}

// StratusControls encodes source controls, not a complete-run cost prediction.
// Preflight, summaries/reflections and runtime vendor internals cannot be made
// free by deriving a request allowance from the number of tool steps.
func StratusControls() ClientControls {
	return ClientControls{DiagnosisToolSteps: 20, MitigationToolSteps: 20, MitigationAttempts: 10, Seconds: 1800, WrapperModelCallCap: 0}
}
