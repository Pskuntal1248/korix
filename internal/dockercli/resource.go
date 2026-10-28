package dockercli

import (
	"context"
	"errors"
	"os/exec"
)

// OSResourceRead drains bounded stdout/stderr without retaining unbounded output.
// Caller owns the fixed read-only argv and response schema.
func OSResourceRead(ctx context.Context, argv ...string) (string, error) {
	return captureResource(exec.CommandContext(ctx, "docker", argv...))
}
func captureResource(cmd *exec.Cmd) (string, error) {
	stdout := &tailCapture{limit: 8192}
	stderr := &tailCapture{limit: 1024}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if e := cmd.Run(); e != nil || stdout.truncated {
		return "", errors.New("resource observation unavailable or oversized")
	}
	return string(stdout.data), nil
}
