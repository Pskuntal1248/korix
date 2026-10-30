package agenthost

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/gateway"
)

// StreamHost runs the agent phase over a private stdin/stdout pipe to a
// locked-down container (see dockercli.AgentSpec). No network, listener, port
// or token is involved: the agent can only talk to the gateway through the
// pipe Korix holds. It implements runner.Agent.
//
// What that proves and does not prove: it removes the host-reachability and
// egress questions a network gateway has, but the container flags themselves
// are only verified by running them on a real daemon, and an agent that needs
// the network (a model API) cannot run this way.
type StreamHost struct {
	Server *gateway.Server
	Start  dockercli.Starter
	Exec   dockercli.Exec // for `docker rm -f` of the agent container
	Spec   dockercli.AgentSpec
	// StopTimeout bounds cleanup; default 30s.
	StopTimeout time.Duration
	// ImageVerifyWait bounds how long a failed image lookup is retried while
	// the started container comes into existence; default 5s.
	ImageVerifyWait time.Duration

	mu         sync.Mutex
	lastStderr string
	exitCode   int
}

// startedImageMatches reports whether the started container runs exactly the
// prepared image ID. h.Start launches `docker run` in the background, so the
// container may not exist yet when this runs (on Docker Desktop for Mac it
// appeared about 200 ms later). A lookup that fails is therefore retried until
// ImageVerifyWait elapses. A lookup that succeeds with a different ID is a real
// mismatch and fails at once: it is never retried, and no tool is served before
// this returns true.
func (h *StreamHost) startedImageMatches(ctx context.Context, want, name string) bool {
	wait := h.ImageVerifyWait
	if wait <= 0 {
		wait = 5 * time.Second
	}
	deadline := time.Now().Add(wait)
	for {
		actual, err := dockercli.ContainerImage(ctx, h.Exec, name)
		if err == nil {
			return actual == want
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// LastStderr is the tail of the agent's stderr from the last run. It is the
// agent's own output: local diagnostics only, never fed back to an agent,
// never trusted, and not part of the result file.
func (h *StreamHost) LastStderr() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lastStderr
}

// Run starts the agent container and serves the gateway on its pipe until the
// agent submits. Outcomes mirror Host.Run.
func (h *StreamHost) Run(ctx context.Context) (runErr error) {
	if h.Server == nil || h.Start == nil || h.Exec == nil {
		return failure.New(failure.Environment, "agent_host_incomplete", errors.New("complete controller host required"))
	}
	if err := h.Server.BeginPhases(); err != nil {
		return failure.New(failure.Environment, "agent_phase_configuration", err)
	}
	spec := h.Spec
	spec.Stream = true
	spec.Network = "" // a stream agent never gets a network
	args, err := dockercli.AgentRunArgs(spec)
	if err != nil {
		return failure.New(failure.Environment, "agent_spec_invalid", err)
	}
	proc, err := h.Start(ctx, args...)
	if err != nil {
		return failure.New(failure.Environment, "agent_start_failed", err)
	}
	served := make(chan error, 1)
	finished := make(chan struct{}) // closed when the serve goroutine is done
	serving := false

	stopT := h.StopTimeout
	if stopT <= 0 {
		stopT = 30 * time.Second
	}
	defer func() {
		h.Server.Close()
		_ = proc.Stdin().Close()
		cctx, cancel := context.WithTimeout(context.Background(), stopT)
		defer cancel()
		// Removing the container ends the docker process and closes stdout,
		// which lets the serve goroutine finish.
		_, removeErr := h.Exec(cctx, "rm", "-f", spec.Name)
		cleanupErr := removeErr
		if serving {
			select {
			case <-finished:
			case <-cctx.Done():
				cleanupErr = errors.Join(cleanupErr, errors.New("agent channel cleanup timed out"))
			}
		}
		// Wait for the docker client to exit, but never forever: if removing
		// the container did not end it, kill the client.
		waited := make(chan struct{})
		go func() { _ = proc.Wait(); close(waited) }()
		exited := false
		select {
		case <-waited:
			exited = true
		case <-cctx.Done():
			cleanupErr = errors.Join(cleanupErr, errors.New("agent process cleanup timed out"))
			proc.Kill()
			select {
			case <-waited:
				exited = true
			case <-time.After(2 * time.Second):
			}
		}
		if cleanupErr != nil {
			runErr = failure.New(failure.Environment, "agent_cleanup_unverified", errors.Join(runErr, cleanupErr))
		}
		h.mu.Lock()
		if exited {
			h.lastStderr, h.exitCode = proc.Stderr(), proc.ExitCode()
		} else {
			h.lastStderr = ""
			h.exitCode = -1
		}
		h.mu.Unlock()
	}()

	// A production-built agent image is an immutable sha256 ID. Verify the
	// actual started container before accepting even its first gateway request.
	// This prevents image drift from reaching provider/model or app tool effects.
	if strings.HasPrefix(spec.Image, "sha256:") {
		if !h.startedImageMatches(ctx, spec.Image, spec.Name) {
			return failure.New(failure.Environment, "agent_image_unverified", errors.New("started agent image does not match prepared image"))
		}
	}
	serving = true
	go func() { served <- h.Server.ServeStream(ctx, proc.Stdout(), proc.Stdin()); close(finished) }()

	select {
	case err := <-served:
		if h.Server.Submitted() {
			if h.Server.PhaseStopped() {
				return failure.New(failure.Agent, "agent_phase_exhausted", errors.New("agent phase exhausted; submission not accepted as completion"))
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return failure.New(failure.Agent, "agent_channel_failed", err)
		}
		return failure.New(failure.Agent, "agent_exited_without_submit", errors.New("the agent closed its channel before calling submit"))
	case <-ctx.Done():
		return fmt.Errorf("agent phase ended: %w", ctx.Err())
	}
}
