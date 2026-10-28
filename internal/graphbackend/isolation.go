package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

func (b *Backend) isolationOwned(c context.Context, id string) error {
	if b.services[id] == nil || b.primary == b.services[id] || b.isolated == nil {
		return errors.New("isolation outside compiled dependency")
	}
	for _, a := range [][]string{{"network", "inspect", "--format", "{{json .Labels}}", "korix-net-" + b.RunID}, {"container", "inspect", "--format", "{{json .Config.Labels}}", "korix-app-" + b.RunID + "-" + id}} {
		out, e := b.Exec(c, a...)
		var labels map[string]string
		if e != nil || len(out) > 4096 || json.Unmarshal([]byte(out), &labels) != nil || labels[dockercli.LabelRun] != b.RunID || labels[dockercli.LabelManaged] != "true" {
			return errors.New("isolation ownership unverified")
		}
	}
	return nil
}
func (b *Backend) attached(c context.Context, id string) (bool, error) {
	out, e := b.Exec(c, "container", "inspect", "--format", "{{json .NetworkSettings.Networks}}", "korix-app-"+b.RunID+"-"+id)
	var networks map[string]json.RawMessage
	if e != nil || len(out) > 65536 || json.Unmarshal([]byte(out), &networks) != nil || networks == nil {
		return false, errors.New("network attachment unavailable")
	}
	_, ok := networks["korix-net-"+b.RunID]
	return ok, nil
}
func (b *Backend) isolate(c context.Context, f scenario.Fault) (runner.Injection, error) {
	v := runner.Injection{FaultID: f.ID}
	if len(f.Params) != 0 {
		return v, errors.New("isolation accepts no parameters")
	}
	if e := b.isolationOwned(c, f.Target); e != nil {
		return v, e
	}
	if b.isolated[f.Target] {
		return v, errors.New("duplicate isolation")
	}
	before, e := b.attached(c, f.Target)
	if e != nil || !before {
		return v, errors.New("original attachment not confirmed")
	}
	if _, e = b.Exec(c, "network", "disconnect", "korix-net-"+b.RunID, "korix-app-"+b.RunID+"-"+f.Target); e != nil {
		return v, errors.New("network isolation command failed")
	}
	attached, e := b.attached(c, f.Target)
	if e != nil {
		return v, e
	}
	if attached {
		return v, nil
	}
	b.isolated[f.Target] = true
	v.Applied = true
	v.Evidence = "declared dependency detached from run-owned internal network; process state and dependent operation verified separately"
	return v, nil
}

// Reconnect only restores a controller-confirmed injected attachment and alias.
// It cannot attach an arbitrary network or repair unrelated topology changes.
func (b *Backend) ReconnectService(c context.Context, id string) (string, error) {
	if e := b.isolationOwned(c, id); e != nil {
		return "", e
	}
	if !b.isolated[id] {
		return "", errors.New("no confirmed injected isolation for service")
	}
	attached, e := b.attached(c, id)
	if e != nil {
		return "", e
	}
	if !attached {
		if _, e = b.Exec(c, "network", "connect", "--alias", id, "korix-net-"+b.RunID, "korix-app-"+b.RunID+"-"+id); e != nil {
			return "", errors.New("reconnect failed")
		}
	}
	attached, e = b.attached(c, id)
	if e != nil || !attached {
		return "", errors.New("reconnect attachment unconfirmed")
	}
	// Keep injected-state record until the normal final original projection check.
	return "declared run network attachment restored; functional recovery requires independent checks", nil
}
func (b *Backend) VerifyFaultRuntimeInvariants(c context.Context) (runner.RuntimeInvariants, error) {
	if b.recoveryHash != "" {
		if _, e := b.recoveryOperation(c, "verify"); e != nil {
			return runner.RuntimeInvariants{}, e
		}
	}
	if ok, e := b.verifyDeclaredEnvironment(c, true); e != nil {
		return runner.RuntimeInvariants{}, e
	} else if !ok {
		return runner.RuntimeInvariants{Checked: true, Passed: false, Violations: []string{"declared_environment_changed"}}, nil
	}
	if e := b.verifyConfigProjection(c, true); e != nil {
		return runner.RuntimeInvariants{}, e
	}
	v := runner.RuntimeInvariants{Checked: true, Passed: true, Scope: "all original app projections except only confirmed injected dependency network detachment"}
	if len(b.order) == 0 {
		return v, errors.New("graph unavailable")
	}
	for _, id := range b.order {
		var one runner.RuntimeInvariants
		var e error
		if b.cpuFault[id] != 0 && b.isolated[id] {
			return v, errors.New("combined topology/quota fault unsupported")
		}
		if b.cpuFault[id] != 0 {
			one, e = b.services[id].VerifyCPUFaultInvariant(c, b.cpuFault[id])
		} else if b.isolated[id] {
			one, e = b.services[id].VerifyDetachedInvariant(c, "korix-net-"+b.RunID)
		} else {
			one, e = b.services[id].VerifyRuntimeInvariants(c)
		}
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
