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

// IsDaemonError reports whether err is docker's own refusal (an API error
// printed by the CLI as "Error response from daemon: ...", or no daemon at
// all) rather than a command's exit. Docker's documented 125/126/127 codes
// belong to `docker run`; `docker exec` does not document an exit code for
// these, so the text is the signal. It is a heuristic and is checked against
// a real daemon only by the dockerlive tests.
func IsDaemonError(err error) bool {
	var ee *ExitError
	if !errors.As(err, &ee) {
		return false
	}
	return strings.Contains(ee.Stderr, "Error response from daemon") ||
		strings.Contains(ee.Stderr, "Cannot connect to the Docker daemon") ||
		strings.Contains(ee.Stderr, "error during connect")
}

// OSExec runs the real `docker` binary with no shell. It returns stdout; on a
// non-zero exit the error is an *ExitError carrying stderr. Using it needs a
// Docker daemon, and nothing in Korix's unit tests does.
func OSExec(ctx context.Context, args ...string) (string, error) {
	return runCaptured(ctx, exec.CommandContext(ctx, "docker", args...), args)
}

// runCaptured runs cmd and classifies the result as OSExec documents.
func runCaptured(ctx context.Context, cmd *exec.Cmd, args []string) (string, error) {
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

// OSExecCombined is OSExec for commands whose useful output is on stderr too,
// such as `docker logs` (a container's stderr is replayed on docker's stderr).
// It returns stdout then stderr, whatever the exit status.
func OSExecCombined(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err == nil {
		return out.String(), nil
	}
	return out.String(), fmt.Errorf("docker %s: %w", strings.Join(args[:min(len(args), 2)], " "), err)
}
