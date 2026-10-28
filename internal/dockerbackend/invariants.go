package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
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
