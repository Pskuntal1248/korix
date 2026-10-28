package dockerbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"strings"
)

func (b *Backend) VerifyRuntimeInvariants(ctx context.Context) (runner.RuntimeInvariants, error) {
	v := runner.RuntimeInvariants{Scope: "selected image/resource/isolation/network/mount projection against setup; excludes env, data content, running state and dynamic addresses"}
	if b.invariantBaseline == "" {
		return v, errors.New("runtime invariant baseline missing")
	}
	current, e := dockercli.InvariantSnapshot(ctx, b.Exec, b.name)
	if e != nil {
		return v, e
	}
	v.Checked = true
	v.Passed = current == b.invariantBaseline
	if !v.Passed {
		v.Violations = []string{"service_runtime_projection_changed"}
	}
	return v, nil
}

// Only the graph controller calls this for a confirmed temporary detachment.
// No other field or additional network difference is removed from comparison.
func (b *Backend) VerifyDetachedInvariant(ctx context.Context, network string) (runner.RuntimeInvariants, error) {
	v := runner.RuntimeInvariants{Scope: "original runtime projection except controller-confirmed injected network detachment"}
	if network == "" || network != b.NetworkOverride || b.invariantBaseline == "" {
		return v, errors.New("detachment baseline unavailable")
	}
	current, e := dockercli.InvariantSnapshot(ctx, b.Exec, b.name)
	if e != nil {
		return v, e
	}
	encoded, _ := json.Marshal(network)
	line := "network " + string(encoded)
	strip := func(s string) string {
		out := []string{}
		for _, x := range strings.Split(s, "\n") {
			if x != line {
				out = append(out, x)
			}
		}
		return strings.Join(out, "\n")
	}
	if !strings.Contains(b.invariantBaseline, "\n"+line) || strings.Contains(current, "\n"+line) {
		return v, errors.New("selected detached network not confirmed")
	}
	v.Checked = true
	v.Passed = strings.TrimSpace(strip(b.invariantBaseline)) == strings.TrimSpace(current)
	if !v.Passed {
		v.Violations = []string{"service_runtime_projection_changed"}
	}
	return v, nil
}
