package dockercli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ExitError means the docker binary ran and exited non-zero. For `docker exec`
// the code is normally the in-container command's own exit code, except 125
// which docker reserves for its own failures (see ExitCode).
type ExitError struct {
	Code   int
	Stderr string
	Args   []string
}

func (e *ExitError) Error() string {
	head := e.Args
	if len(head) > 2 {
		head = head[:2]
	}
	return fmt.Sprintf("docker %s: exit %d: %s", strings.Join(head, " "), e.Code, e.Stderr)
}

// ExitCode extracts the docker process exit code from err. ok is false when
// err is not an ExitError, meaning docker did not run to completion (binary
// missing, context cancelled, killed). Callers must treat !ok, and code 125,
// as infrastructure failure, never as a result about the app.
func ExitCode(err error) (code int, ok bool) {
	var ee *ExitError
	if errors.As(err, &ee) {
		return ee.Code, true
	}
	return 0, false
}

// OSExec runs the real `docker` binary with no shell. It returns stdout; on a
// non-zero exit the error is an *ExitError carrying stderr. Using it needs a
// Docker daemon, and nothing in Korix's unit tests does.
func OSExec(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err == nil {
		return out.String(), nil
	}
	var xe *exec.ExitError
	if errors.As(err, &xe) && ctx.Err() == nil {
		return out.String(), &ExitError{Code: xe.ExitCode(), Stderr: strings.TrimSpace(errb.String()), Args: args}
	}
	if ctx.Err() != nil {
		return out.String(), fmt.Errorf("docker %s: %w", strings.Join(args[:min(len(args), 2)], " "), ctx.Err())
	}
	return out.String(), fmt.Errorf("docker %s: %w", strings.Join(args[:min(len(args), 2)], " "), err)
}
