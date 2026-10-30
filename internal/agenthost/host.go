// Package agenthost runs the agent phase: it serves the tool gateway for one
// run, starts the agent, and ends when the agent submits, exits, or the phase
// deadline passes. It implements runner.Agent.
//
// It owns no Docker knowledge and no network choice. How the agent is started
// is a Launcher and how it reaches the gateway is a Transport; the real Docker
// versions depend on facts that are not yet verified (see docs/agent-runtime.md).
package agenthost

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/gateway"
)

// Transport opens the endpoint the gateway serves on and says what URL the
// agent must use to reach it.
type Transport interface {
	Listen(ctx context.Context) (ln net.Listener, agentURL string, err error)
}

// Launch is everything an agent is given: nothing about the fault, the checks
// or the baseline.
type Launch struct {
	GatewayURL string
	Token      string // secret: pass by environment name only, never in argv or logs
	Task       string
}

// Launcher starts the agent and reports when it ends.
type Launcher interface {
	Start(ctx context.Context, l Launch) error
	// Wait blocks until the agent has exited (nil error even for a non-zero
	// exit; the exit itself is not a gateway concern) or ctx ends.
	Wait(ctx context.Context) error
	// Stop must be safe to call after a failed Start and more than once.
	Stop(ctx context.Context) error
}

// Host implements runner.Agent.
type Host struct {
	Server    *gateway.Server // Token is set by Run; the rest is the caller's
	Transport Transport
	Launcher  Launcher
	Task      string
	// StopTimeout bounds Stop and listener shutdown; default 20s.
	StopTimeout time.Duration
}

// Run serves the gateway and runs the agent until it submits.
//
// Outcomes: nil when the agent called submit. An agent-class error when it
// exited without submitting. An environment-class error when the gateway or
// launcher could not start. The context's error when the phase deadline or a
// cancel ended it (the runner classifies that).
func (h *Host) Run(ctx context.Context) (runErr error) {
	if h.Server == nil || h.Transport == nil || h.Launcher == nil {
		return failure.New(failure.Environment, "agent_host_incomplete", errors.New("complete controller host required"))
	}
	if err := h.Server.BeginPhases(); err != nil {
		return failure.New(failure.Environment, "agent_phase_configuration", err)
	}
	tok, err := gateway.NewToken()
	if err != nil {
		return failure.New(failure.Environment, "gateway_token_failed", err)
	}
	h.Server.Token = tok
	ln, url, err := h.Transport.Listen(ctx)
	if err != nil {
		return failure.New(failure.Environment, "gateway_listen_failed", err)
	}
	srv := &http.Server{Handler: h.Server.Handler(), ReadHeaderTimeout: 10 * time.Second}
	served := make(chan struct{})
	go func() { _ = srv.Serve(ln); close(served) }()

	stopT := h.StopTimeout
	if stopT <= 0 {
		stopT = 20 * time.Second
	}
	defer func() {
		// Access ends first, then the process, using a fresh context so a
		// cancelled phase still cleans up.
		h.Server.Close()
		sctx, cancel := context.WithTimeout(context.Background(), stopT)
		defer cancel()
		_ = srv.Shutdown(sctx)
		_ = srv.Close()
		<-served
		if err := h.Launcher.Stop(sctx); err != nil {
			runErr = failure.New(failure.Environment, "agent_cleanup_unverified", errors.Join(runErr, err))
		}
	}()

	if err := h.Launcher.Start(ctx, Launch{GatewayURL: url, Token: tok, Task: h.Task}); err != nil {
		return failure.New(failure.Environment, "agent_start_failed", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- h.Launcher.Wait(ctx) }()

	select {
	case <-h.Server.SubmitCh():
		if h.Server.PhaseStopped() {
			return failure.New(failure.Agent, "agent_phase_exhausted", errors.New("agent phase exhausted; submission not accepted as completion"))
		}
		return nil
	case err := <-exited:
		// The agent may have submitted just before exiting.
		select {
		case <-h.Server.SubmitCh():
			if h.Server.PhaseStopped() {
				return failure.New(failure.Agent, "agent_phase_exhausted", errors.New("agent phase exhausted; submission not accepted as completion"))
			}
			return nil
		default:
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return failure.New(failure.Agent, "agent_wait_failed", err)
		}
		return failure.New(failure.Agent, "agent_exited_without_submit", errors.New("the agent exited before calling submit"))
	case <-ctx.Done():
		return fmt.Errorf("agent phase ended: %w", ctx.Err())
	}
}
