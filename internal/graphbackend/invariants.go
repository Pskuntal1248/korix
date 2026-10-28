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
	v := runner.RuntimeInvariants{Checked: true, Passed: true, Scope: "all declared app services' selected runtime projection; declared non-secret environment, JSON config and recovery archive identity included; other volume contents/helpers/network policy beyond attachment excluded"}
	if ok, e := b.verifyDeclaredEnvironment(ctx, false); e != nil {
		return v, e
	} else if !ok {
		v.Passed = false
		v.Violations = append(v.Violations, "declared_environment_changed")
	}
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

func (b *Backend) verifyDeclaredEnvironment(c context.Context, fault bool) (bool, error) {
	if b.Prepared == nil {
		return false, errors.New("declared environment baseline unavailable")
	}
	passed := true
	for _, service := range b.Prepared.Application.Services {
		want := map[string]string{}
		for k, v := range service.Environment {
			want[k] = v
		}
		if fault {
			for k, v := range b.envFaultValues[service.ID] {
				if _, declared := want[k]; declared {
					want[k] = v
				}
			}
		}
		be := b.services[service.ID]
		if be == nil {
			return false, errors.New("declared service missing")
		}
		ok, e := be.DeclaredEnvironment(c, want)
		if e != nil {
			return false, e
		}
		passed = passed && ok
	}
	return passed, nil
}
