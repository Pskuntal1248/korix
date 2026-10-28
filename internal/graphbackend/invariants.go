package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/runner"
)

func (b *Backend) VerifyRuntimeInvariants(ctx context.Context) (runner.RuntimeInvariants, error) {

	if b.recoveryHash != "" {
		if _, e := b.recoveryOperation(ctx, "verify"); e != nil {
			return runner.RuntimeInvariants{}, e
		}
	}
	v := runner.RuntimeInvariants{Checked: true, Passed: true, Scope: "all declared app services' selected runtime projection; declared JSON config and recovery archive identity included; other volume contents/helpers/network policy beyond attachment excluded"}
	if e := b.verifyConfigProjection(ctx, false); e != nil {
		if e == errConfigChanged {
			v.Passed = false
			v.Violations = append(v.Violations, "declared_json_config_changed")
		} else {
			return v, e
		}
	}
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

func (b *Backend) verifyConfigProjection(c context.Context, fault bool) error {
	if b.configPlan == nil {
		return nil
	}
	values, e := b.configOperation(c, "read", "", "")
	if e != nil {
		return e
	}
	for key, want := range b.configPlan.Config.Values {
		if fault && b.configMissing[key] {
			if _, exists := values[key]; exists {
				return errConfigChanged
			}
			continue
		}
		if _, exists := values[key]; !exists {
			return errConfigChanged
		}
		if fault {
			if injected, ok := b.configFaultValues[key]; ok {
				want = injected
			}
		}
		if values[key] != want {
			return errConfigChanged
		}
	}
	return nil
}

var errConfigChanged = errors.New("declared JSON config projection changed")
