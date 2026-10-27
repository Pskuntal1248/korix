package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// agentBackend is what an agent run needs from the app side: the runner's
// Backend, the tool gateway's Executor, and the agent image Setup built.
type agentBackend interface {
	runner.Backend
	gateway.Executor
	AgentImage() string
}

// Replaced by tests; production uses real Docker.
var (
	newAgentBackend = func(runID, projectDir string) agentBackend { return dockerbackend.NewOS(runID, projectDir) }
	agentStart      = dockercli.OSStart
	agentExec       = dockercli.OSExec
	newBroker       = func(c llmbroker.Config) (gateway.Broker, error) { return llmbroker.New(c) }
)

// implementedTools are the gateway tools this build serves. A scenario that
// lists any other tool is refused up front rather than run with a tool that
// answers "not implemented" mid-run.
var implementedTools = map[string]bool{"get_env": true, "set_env": true, "submit": true, "llm": true, "http_get": true}

// agentSupport explains why a scenario cannot run with an agent in this build.
func agentSupport(s *scenario.Scenario) error {
	a := s.Agent
	switch {
	case a == nil:
		return fmt.Errorf("%s mode needs an agent block", s.Mode)
	case a.Runtime != "command" || a.Build == nil:
		return fmt.Errorf("agents run only in a container here: use agent.runtime: command with agent.build (the agent never runs on the host)")
	}
	for _, t := range a.Tools {
		if !implementedTools[t] {
			return fmt.Errorf("agent tool %q is not implemented in this build (implemented: get_env, set_env, http_get, llm, submit)", t)
		}
	}
	return nil
}

// newAgent builds the runner.Agent for a run: the tool gateway plus the
// locked-down agent container on a private stdin/stdout channel. The returned
// closer releases the audit file.
func newAgent(s *scenario.Scenario, be agentBackend, runID, outDir string) (runner.Agent, io.Closer, error) {
	return newAgentWithEnv(s, be, runID, outDir, "")
}

func newAgentWithEnv(s *scenario.Scenario, be agentBackend, runID, outDir, envFile string) (runner.Agent, io.Closer, error) {
	lim := gateway.Limits{MaxCalls: s.Agent.MaxSteps}
	var broker gateway.Broker
	if l := s.Agent.LLM; l != nil {
		lim.MaxLLMCalls = l.MaxCalls
		b, err := newBroker(llmbroker.Config{Endpoint: l.Endpoint, Model: l.Model, KeyEnv: l.KeyEnv, KeyFile: envFile, ReasoningEffort: l.ReasoningEffort, MaxTokens: l.MaxTokens,
			InPerM: l.InPricePerM, OutPerM: l.OutPricePerM, MaxRunUSD: l.MaxCostUSD, Provider: l.Provider, ToolNames: s.Agent.Tools})
		if err != nil {
			return nil, nil, err
		}
		broker = b
	}
	pol, err := gateway.NewPolicy(s.Agent.Tools, nil, lim)
	if err != nil {
		return nil, nil, err
	}
	actions, err := os.OpenFile(filepath.Join(outDir, "tool-actions.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, nil, err
	}
	audit, err := os.OpenFile(filepath.Join(outDir, "gateway-audit.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		actions.Close()
		return nil, nil, err
	}
	var evidenceErr error
	var mu sync.Mutex
	visible := map[string]bool{}
	for _, k := range s.Agent.VisibleEnv {
		visible[k] = true
	}
	srv := &gateway.Server{Record: func(a gateway.Action) error {
		mu.Lock()
		defer mu.Unlock()
		if evidenceErr != nil {
			return evidenceErr
		}
		b, e := json.Marshal(a)
		if e == nil {
			_, e = actions.Write(append(b, '\n'))
		}
		if e == nil {
			e = actions.Sync()
		}
		evidenceErr = e
		return e
	}, Policy: pol, Exec: be, Broker: broker, VisibleEnv: visible, Audit: func(line string) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintln(audit, line) // lines never carry values or a token
	}}
	host := &agenthost.StreamHost{
		Server: srv, Start: agentStart, Exec: agentExec,
		Spec: dockercli.AgentSpec{
			Name: "korix-agent-" + runID, RunID: runID,
			Env:     map[string]string{"KORIX_TASK": s.Agent.AgentTask()},
			Command: strings.Fields(s.Agent.Entrypoint),
		},
	}
	return agentFunc(func(ctx context.Context) error {
		host.Spec.Image = be.AgentImage() // built during setup
		err := host.Run(ctx)
		if measured, ok := broker.(interface{ Usage() llmbroker.Usage }); ok {
			b, e := json.MarshalIndent(measured.Usage(), "", "  ")
			if e == nil {
				e = durableEvidence(filepath.Join(outDir, "model-usage.json"), append(b, '\n'))
			}
			if e != nil {
				return errors.Join(err, e)
			}
		}
		mu.Lock()
		ee := evidenceErr
		mu.Unlock()
		if ee != nil {
			return errors.Join(err, ee)
		}
		// The agent's own stderr, for local diagnostics only: untrusted, never
		// fed back to an agent, kept out of result.json.
		if tail := host.LastStderr(); tail != "" {
			_ = os.WriteFile(filepath.Join(outDir, "agent-stderr.log"), []byte(tail), 0o644)
		}
		return err
	}), evidenceCloser{audit, actions}, nil
}

type agentFunc func(context.Context) error

func (f agentFunc) Run(ctx context.Context) error { return f(ctx) }

type evidenceCloser struct{ a, b io.Closer }

func (c evidenceCloser) Close() error { return errors.Join(c.a.Close(), c.b.Close()) }

func durableEvidence(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".evidence-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
