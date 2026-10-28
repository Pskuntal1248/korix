package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/runner"
)

func (b *Backend) VerifyRuntimeInvariants(ctx context.Context) (runner.RuntimeInvariants, error) {
	v := runner.RuntimeInvariants{Checked: true, Passed: true, Scope: "all declared app services' selected runtime projection; helpers, volumes' contents and network policy beyond attachment are excluded"}
	if len(b.order) == 0 {
		return v, errors.New("graph invariant baseline unavailable")
	}
	for _, id := range b.order {
		one, e := b.services[id].VerifyRuntimeInvariants(ctx)
		if e != nil {
			return v, e
		}
		if !one.Passed {
			v.Passed = false
			v.Violations = append(v.Violations, id+":service_runtime_projection_changed")
		}
	}
	return v, nil
}
