package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/runner"
)

func (b *Backend) ActionConstraintError() error { return b.actionConstraintError }

// Non-writable declared config/env stays original or exactly injected. Allowed
// writable keys can take intermediate repair candidates. No health/data assertion:
// scoped restart and snapshot restore may legitimately pass through downtime.
func (b *Backend) CheckActionConstraints(c context.Context) error {
	if b.actionConstraintError != nil {
		return b.actionConstraintError
	}
	latch := func(e error) error { b.actionConstraintError = e; return e }
	unknown := func() error {
		return latch(failure.New(failure.Environment, "action_constraints_unverified", errors.New("mutation-boundary runtime observation unavailable")))
	}
	violated := func() error {
		return latch(failure.New(failure.Agent, "action_constraint_violated", errors.New("mutation-boundary runtime constraint violated")))
	}
	if b.Prepared == nil || len(b.order) == 0 {
		return unknown()
	}
	if b.helperEvidenceError != nil {
		return unknown()
	}
	for _, svc := range b.Prepared.Application.Services {
		be := b.services[svc.ID]
		if be == nil {
			return unknown()
		}
		for key, want := range svc.Environment {
			if b.serviceEnvKeys[svc.ID][key] || (be == b.primary && b.primaryEnvWritable) {
				continue
			}
			ok, e := be.DeclaredEnvironment(c, map[string]string{key: want})
			if e != nil {
				return unknown()
			}
			if !ok {
				fault, exists := b.envFaultValues[svc.ID][key]
				if !exists {
					return violated()
				}
				ok, e = be.DeclaredEnvironment(c, map[string]string{key: fault})
				if e != nil {
					return unknown()
				}
				if !ok {
					return violated()
				}
			}
		}
	}
	if b.configPlan != nil {
		values, e := b.configOperation(c, "read", "", "")
		if e != nil {
			return unknown()
		}
		for key, want := range b.configPlan.Config.Values {
			if b.configKeys[key] {
				continue
			}
			got, exists := values[key]
			if !exists {
				if b.configMissing[key] {
					continue
				}
				return violated()
			}
			if got == want {
				continue
			}
			if fault, ok := b.configFaultValues[key]; !ok || got != fault {
				return violated()
			}
		}
	}
	for _, id := range b.order {
		be := b.services[id]
		if be == nil {
			return unknown()
		}
		v, e := be.VerifyRuntimeInvariants(c)
		if e != nil {
			return unknown()
		}
		if v.Passed {
			continue
		}
		var alternative runner.RuntimeInvariants
		if b.cpuFault[id] != 0 && b.isolated[id] {
			return unknown()
		}
		if b.cpuFault[id] != 0 {
			alternative, e = be.VerifyCPUFaultInvariant(c, b.cpuFault[id])
		} else if b.isolated[id] {
			alternative, e = be.VerifyDetachedInvariant(c, "korix-net-"+b.RunID)
		} else {
			return violated()
		}
		if e != nil {
			return unknown()
		}
		if !alternative.Checked {
			return unknown()
		}
		if !alternative.Passed {
			return violated()
		}
	}
	return nil
}
