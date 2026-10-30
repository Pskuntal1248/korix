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
	"time"

	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/anthropicgateway"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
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
	newGraphAgentBackend = func(runID, projectDir string, p application.Policy) *graphbackend.Backend {
		return graphbackend.NewOS(runID, projectDir, p)
	}
	newAgentBackend = func(runID, projectDir string) agentBackend { return dockerbackend.NewOS(runID, projectDir) }
	agentStart      = dockercli.OSStart
	agentExec       = dockercli.OSExec
	newBroker       = func(c llmbroker.Config) (gateway.Broker, error) { return llmbroker.New(c) }
)

// implementedTools are the gateway tools this build serves. A scenario that
// lists any other tool is refused up front rather than run with a tool that
// answers "not implemented" mid-run.
func agentSupport(s *scenario.Scenario) error { return admission.AgentSupport(s) }

// newAgent builds the runner.Agent for a run: the tool gateway plus the
// locked-down agent container on a private stdin/stdout channel. The returned
// closer releases the audit file.
func newAgent(s *scenario.Scenario, be agentBackend, runID, outDir string) (runner.Agent, io.Closer, error) {
	return newAgentWithEnv(s, be, runID, outDir, "")
}

func newAgentWithEnv(s *scenario.Scenario, be agentBackend, runID, outDir, envFile string) (runner.Agent, io.Closer, error) {
	return newAgentWithResolvedKey(s, be, runID, outDir, envFile, "")
}

// applyScoredCaps enforces the scored-admission hard caps on the app and
// agent containers. Fail-closed: a backend that cannot take caps refuses the
// run rather than silently running uncapped under an exclusive declaration.
func applyScoredCaps(be runner.Backend, spec *dockercli.AgentSpec, enf *admission.ScoredEnforcement) error {
	if enf == nil {
		return nil
	}
	b, ok := be.(*dockerbackend.Backend)
	if !ok {
		return errors.New("scored admission: app backend cannot enforce the measured hard cap")
	}
	b.MemoryMB = int(enf.AppMiB)
	if spec != nil {
		spec.MemoryMB = int(enf.AgentMiB)
	}
	return nil
}
func newAgentWithResolvedKey(s *scenario.Scenario, be agentBackend, runID, outDir, envFile, resolvedKey string, scoredEnforcement ...*admission.ScoredEnforcement) (runner.Agent, io.Closer, error) {
	return newAgentWithSharedLedger(s, be, runID, outDir, envFile, resolvedKey, nil, scoredEnforcement...)
}

// newAgentWithSharedLedger attaches the run's broker to the experiment's
// aggregate ledger. A shared (persisted, experiment-owned) ledger always wins;
// without one, a run carrying a model broker opens a per-run ledger from the
// scenario's bounds - accounting is mandatory either way.
func newAgentWithSharedLedger(s *scenario.Scenario, be agentBackend, runID, outDir, envFile, resolvedKey string, shared *experiment.Ledger, scoredEnforcement ...*admission.ScoredEnforcement) (runner.Agent, io.Closer, error) {
	lim := gateway.Limits{MaxCalls: s.Agent.MaxSteps}
	var broker gateway.Broker
	var gwLedger interface{ Step() error } // nil interface unless a real ledger is wired
	if shared != nil {
		gwLedger = shared // external agents without an LLM still consume tool steps
	}
	if l := s.Agent.LLM; l != nil {
		lim.MaxLLMCalls = l.MaxCalls
		modelTimeout := time.Duration(0)
		if l.ProductProfile == "sregym-mini-sre" {
			modelTimeout = 660 * time.Second
			lim.ModelTimeout = modelTimeout
		}
		if l.NativeEnvelope == "full-client" {
			lim.MaxPrompt = 128 << 10
		}
		var nativePrice *anthropicgateway.PricePolicy
		var nativeHTTP *anthropicgateway.HTTPPolicy
		if n := l.NativeMessages; n != nil {
			nativePrice = &anthropicgateway.PricePolicy{Model: l.Model, ContextTokens: n.ContextTokens, MaxOutputTokens: n.MaxOutputTokens, InputUSDPerMillion: l.InPricePerM, CacheWriteUSDPerMillion: n.CacheWritePricePerM, OutputUSDPerMillion: l.OutPricePerM}
			nativeHTTP = &anthropicgateway.HTTPPolicy{RawQuery: n.RawQuery, Beta: n.Beta, Version: n.Version}
		}
		b, err := newBroker(llmbroker.Config{NativeMessagesPolicy: nativePrice, NativeMessagesHTTPPolicy: nativeHTTP, ExtendedNative: l.NativeEnvelope == "full-client", ResolvedKey: resolvedKey, Endpoint: l.Endpoint, Model: l.Model, KeyEnv: l.KeyEnv, KeyFile: envFile, ReasoningEffort: l.ReasoningEffort, MaxTokens: l.MaxTokens, Timeout: modelTimeout,
			InPerM: l.InPricePerM, OutPerM: l.OutPricePerM, MaxRunUSD: l.MaxCostUSD, Provider: l.Provider, ToolNames: s.Agent.Tools})
		if err != nil {
			return nil, nil, err
		}
		// A run with a model broker is an experiment run path: it MUST carry
		// an aggregate budget ledger. Missing or invalid bounds fail closed
		// before any provider effect - accounting can never be bypassed.
		led := shared
		if led == nil {
			steps := s.Agent.MaxSteps
			if steps <= 0 {
				steps = gateway.DefaultMaxCalls // matches the gateway's own default
			}
			calls, tokens := l.MaxCalls, l.MaxTokens
			totalTokens := l.MaxTotalTokens
			if totalTokens == 0 {
				totalTokens = calls * tokens
			}
			if calls > 0 && tokens > 0 && tokens > (1<<62)/calls {
				return nil, nil, errors.New("experiment budget token bound overflows")
			}
			var err error
			led, err = experiment.OpenLedger(experiment.Budget{
				MaxUSD: l.MaxCostUSD, MaxCalls: calls, MaxTokens: totalTokens,
				MaxSteps: steps, MaxSeconds: int(s.Limits.Agent.Duration / time.Second),
			}, time.Now())
			if err != nil {
				return nil, nil, fmt.Errorf("experiment budget unavailable: %w", err)
			}
		}
		lb, ok := b.(interface {
			SetExperimentLedger(*experiment.Ledger, string)
		})
		if !ok {
			return nil, nil, errors.New("model broker cannot carry the experiment budget ledger")
		}
		lb.SetExperimentLedger(led, runID)
		gwLedger = led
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
	trajectory, e := os.OpenFile(filepath.Join(outDir, "trajectory-private.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		audit.Close()
		actions.Close()
		return nil, nil, e
	}
	contextBytes, e := json.Marshal(map[string]any{"api_version": "korix/agent-context-v1alpha1", "task": gateway.RetentionText(s.Agent.AgentTask()), "tools": s.Agent.Tools, "allowed_services": s.Agent.AllowedServices, "service_env_keys": s.Agent.ServiceEnvKeys, "service_config_keys": s.Agent.ServiceConfigKeys, "visible_env_names": s.Agent.VisibleEnv})
	if e == nil {
		e = durableEvidence(filepath.Join(outDir, "agent-context-private.json"), append(contextBytes, '\n'))
	}
	if e != nil {
		trajectory.Close()
		audit.Close()
		actions.Close()
		return nil, nil, e
	}

	// Only write a catalog when every application tool has an exact shared
	// schema. Unsupported legacy tools do not silently become MCP-compatible.
	if catalog, catalogErr := llmbroker.MCPTools(s.Agent.Tools); catalogErr == nil {
		raw, err := json.MarshalIndent(catalog, "", "  ")
		if err == nil {
			err = durableEvidence(filepath.Join(outDir, "mcp-tools-private.json"), append(raw, '\n'))
		}
		if err != nil {
			trajectory.Close()
			audit.Close()
			actions.Close()
			return nil, nil, err
		}
	}
	var trajectoryBytes int
	var evidenceErr error
	var mu sync.Mutex
	visible := map[string]bool{}
	for _, k := range s.Agent.VisibleEnv {
		visible[k] = true
	}
	allowedServices := map[string]bool{}
	for _, id := range s.Agent.AllowedServices {
		allowedServices[id] = true
	}
	writeKeys := map[string]map[string]bool{}
	for id, keys := range s.Agent.ServiceEnvKeys {
		writeKeys[id] = map[string]bool{}
		for _, k := range keys {
			writeKeys[id][k] = true
		}
	}
	configKeys := map[string]map[string]bool{}
	for id, keys := range s.Agent.ServiceConfigKeys {
		configKeys[id] = map[string]bool{}
		for _, key := range keys {
			configKeys[id][key] = true
		}
	}
	phases := gateway.PhaseLimits{}
	if configured := s.Agent.Phases; configured != nil {
		phases.Diagnosis = gateway.PhaseBound{MaxCalls: configured.Diagnosis.MaxCalls, MaxLLMCalls: configured.Diagnosis.MaxLLMCalls, Timeout: configured.Diagnosis.Timeout.Duration}
		phases.Repair = gateway.PhaseBound{MaxCalls: configured.Repair.MaxCalls, MaxLLMCalls: configured.Repair.MaxLLMCalls, Timeout: configured.Repair.Timeout.Duration}
	}
	telemetry := gateway.TelemetryRoutes{}
	if t := s.Agent.Telemetry; t != nil {
		telemetry.PrometheusService = t.PrometheusService
		telemetry.JaegerService = t.JaegerService
	}
	srv := &gateway.Server{Telemetry: telemetry, Phases: phases, ServiceConfigKeys: configKeys, ServiceEnvKeys: writeKeys, RequireDiagnosisBeforeMutation: s.Diagnosis != nil, Ledger: gwLedger, Trace: func(row gateway.TraceEvent) error {
		mu.Lock()
		defer mu.Unlock()
		if evidenceErr != nil {
			return evidenceErr
		}
		b, e := json.Marshal(gateway.RetainedTrace(row))
		if e == nil && trajectoryBytes+len(b)+1 > 16<<20 {
			e = errors.New("private trajectory exceeds16MiB")
		}
		if e == nil {
			_, e = trajectory.Write(append(b, '\n'))
			trajectoryBytes += len(b) + 1
		}
		if e == nil {
			e = trajectory.Sync()
		}
		evidenceErr = e
		return e
	}, AllowedServices: allowedServices, Record: func(a gateway.Action) error {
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
	if s.Agent.LLM != nil {
		host.Spec.Env["KORIX_MODEL_MAX_TOKENS"] = fmt.Sprint(s.Agent.LLM.MaxTokens)
		if s.Agent.LLM.ProductProfile != "" {
			host.Spec.Env["KORIX_PRODUCT_PROFILE"] = s.Agent.LLM.ProductProfile
			host.Spec.Env["KORIX_AGENT_SECONDS"] = fmt.Sprint(s.Limits.Agent.Duration.Seconds())
			host.Spec.Env["KORIX_AGENT_MAX_STEPS"] = fmt.Sprint(s.Agent.MaxSteps)
		}
		if n := s.Agent.LLM.NativeMessages; n != nil {
			host.Spec.Env["KORIX_ANTHROPIC_MODEL"] = s.Agent.LLM.Model
			host.Spec.Env["KORIX_ANTHROPIC_BETA"] = n.Beta
			host.Spec.Env["KORIX_ANTHROPIC_QUERY"] = n.RawQuery
			host.Spec.Env["KORIX_ANTHROPIC_VERSION"] = n.Version
		}
		if s.Agent.LLM.NativeEnvelope == "full-client" {
			host.Spec.Env["KORIX_NATIVE_ENVELOPE"] = "full-client"
		}
	}
	var scoredEnf *admission.ScoredEnforcement
	if len(scoredEnforcement) > 0 {
		scoredEnf = scoredEnforcement[0]
	}
	if e := applyScoredCaps(be, &host.Spec, scoredEnf); e != nil {
		actions.Close()
		audit.Close()
		return nil, nil, e
	}
	return agentFunc(func(ctx context.Context) error {
		host.Spec.Image = be.AgentImage() // built during setup
		err := host.Run(ctx)
		phaseBytes, phaseErr := json.MarshalIndent(srv.PhaseUsage(), "", "  ")
		if phaseErr == nil {
			phaseErr = durableEvidence(filepath.Join(outDir, "agent-phase-usage.json"), append(phaseBytes, '\n'))
		}
		if phaseErr != nil {
			return failure.New(failure.Environment, "agent_phase_evidence_failed", errors.Join(err, phaseErr))
		}
		if measured, ok := broker.(interface{ Usage() llmbroker.Usage }); ok {
			b, e := json.MarshalIndent(measured.Usage(), "", "  ")
			if e == nil {
				e = durableEvidence(filepath.Join(outDir, "model-usage.json"), append(b, '\n'))
			}
			if e != nil {
				return failure.New(failure.Environment, "model_usage_evidence_failed", errors.Join(err, e))
			}
		}
		mu.Lock()
		ee := evidenceErr
		mu.Unlock()
		if ee != nil {
			return failure.New(failure.Environment, "private_run_evidence_failed", errors.Join(err, ee))
		}
		// The agent's own stderr, for local diagnostics only: untrusted, never
		// fed back to an agent, kept out of result.json.
		if tail := host.LastStderr(); tail != "" {
			_ = os.WriteFile(filepath.Join(outDir, "agent-stderr.log"), []byte(gateway.RetentionText(tail)), 0o600)
		}
		return err
	}), evidenceCloser{audit, actions, trajectory}, nil
}

type agentFunc func(context.Context) error

func (f agentFunc) Run(ctx context.Context) error { return f(ctx) }

type evidenceCloser struct{ a, b, c io.Closer }

func (c evidenceCloser) Close() error { return errors.Join(c.a.Close(), c.b.Close(), c.c.Close()) }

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
