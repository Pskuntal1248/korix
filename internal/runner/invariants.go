package runner

import (
	"context"
	"errors"
)

type RuntimeInvariants struct {
	Checked    bool     `json:"checked"`
	Passed     bool     `json:"passed"`
	Violations []string `json:"violations,omitempty"`
	Scope      string   `json:"scope"`
}
type invariantBackend interface {
	VerifyRuntimeInvariants(context.Context) (RuntimeInvariants, error)
}

func verifyRuntimeInvariants(ctx context.Context, b Backend) (*RuntimeInvariants, error) {
	verifier, ok := b.(invariantBackend)
	if !ok {
		return nil, nil
	}
	v, e := verifier.VerifyRuntimeInvariants(ctx)
	if e != nil {
		return nil, e
	}
	if !v.Checked {
		return nil, errors.New("runtime invariants not checked")
	}
	return &v, nil
}
