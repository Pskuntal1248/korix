package agenthost

import (
	"context"
	"errors"
	"fmt"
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

	mu         sync.Mutex
	lastStderr string
	exitCode   int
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
func (h *StreamHost) Run(ctx context.Context) error {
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
	go func() {
		served <- h.Server.ServeStream(ctx, proc.Stdout(), proc.Stdin())
		close(finished)
	}()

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
		_, _ = h.Exec(cctx, "rm", "-f", spec.Name)
		select {
		case <-finished:
		case <-cctx.Done():
		}
		// Wait for the docker client to exit, but never forever: if removing
		// the container did not end it, kill the client.
		waited := make(chan struct{})
		go func() { _ = proc.Wait(); close(waited) }()
		select {
		case <-waited:
		case <-cctx.Done():
			proc.Kill()
			select {
			case <-waited:
			case <-time.After(2 * time.Second):
			}
		}
		h.mu.Lock()
		h.lastStderr, h.exitCode = proc.Stderr(), proc.ExitCode()
		h.mu.Unlock()
	}()

	select {
	case err := <-served:
		if h.Server.Submitted() {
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
