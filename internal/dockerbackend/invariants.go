package dockerbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"strings"
)

func (b *Backend) VerifyRuntimeInvariants(ctx context.Context) (runner.RuntimeInvariants, error) {
	if b.sourcePlan != nil && b.sourceSnapshot {
		if _, e := sourcerepair.VerifyCandidate(b.sourceDir, *b.sourcePlan); e != nil {
			b.sourceErr = e
		}
	}
	if b.sourceErr != nil {
		return runner.RuntimeInvariants{}, errors.New("source candidate evidence unavailable")
	}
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
	if b.sourceCurrentImage != "" {
		v.Passed = sameRuntimeExceptImage(b.invariantBaseline, current, b.sourceCurrentImage)
	}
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

// CPU fault-only comparison changes exactly nano_cpus, not any other field.
func (b *Backend) VerifyCPUFaultInvariant(c context.Context, n int64) (runner.RuntimeInvariants, error) {
	v := runner.RuntimeInvariants{Scope: "original projection except confirmed injected CPU quota"}
	if b.invariantBaseline == "" || n <= 0 {
		return v, errors.New("CPU baseline unavailable")
	}
	now, e := dockercli.InvariantSnapshot(c, b.Exec, b.name)
	if e != nil {
		return v, e
	}
	lines := strings.Split(b.invariantBaseline, "\n")
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(lines[0]), &fields) != nil {
		return v, errors.New("CPU baseline malformed")
	}
	fields["nano_cpus"], _ = json.Marshal(n)
	raw, _ := json.Marshal(fields)
	lines[0] = string(raw)
	v.Checked = true
	v.Passed = strings.Join(lines, "\n") == now
	if !v.Passed {
		v.Violations = []string{"service_runtime_projection_changed"}
	}
	return v, nil
}
