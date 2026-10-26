package dockercli

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// OSExec runs the real `docker` binary with no shell. It returns stdout; on
// failure the error carries stderr. Using it needs a Docker daemon, and
// nothing in Korix's tests does.
func OSExec(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("docker %s: %w: %s", strings.Join(args[:min(len(args), 2)], " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}
