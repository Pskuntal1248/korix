// Package scenario defines the Korix Scenario file: the contract between a
// user's app, the fault to inject, the agent under test and the hidden checks
// that decide whether the app recovered.
//
// Field choices are provisional. Accepting a value here (for example a mode or
// fault type) does not mean the engine can run it yet.
//
// The shape follows the structure used by SREGym (app + fault + reset +
// separate evaluator) but is Docker/Compose based and adds Korix's own modes.
package scenario

import (
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
	"sort"
	"time"
)

const (
	APIVersion = "korix/v1alpha1"
	Kind       = "Scenario"
)

// Mode selects how a run is graded. All modes share one engine.
type Mode string

const (
	// ModeIncidentLibrary injects a fault from the postmortem-based library.
	ModeIncidentLibrary Mode = "incident_library"
	// ModeCustomFault injects a fault the user defined in the file.
	ModeCustomFault Mode = "custom_fault"
	// ModeBenchmark runs several agent variants under identical conditions.
	ModeBenchmark Mode = "benchmark"
	// ModeResilience injects faults with no agent, to measure the app itself.
	ModeResilience Mode = "resilience"
	// ModeBaseline measures the app as-is: no fault, no agent. korix
	// bootstrap constructs these in-process to capture a measured resource
	// and behavior baseline under its bounded envelope.
	ModeBaseline Mode = "baseline"
)

// WithoutAgent reports whether the mode runs with no agent: resilience
// measures the app under faults, baseline measures it as-is.
func (m Mode) WithoutAgent() bool { return m == ModeResilience || m == ModeBaseline }

// Scenario is the root document.
type Scenario struct {
	Stability  *Stability          `yaml:"stability,omitempty"`
	Diagnosis  *diagnosis.Expected `yaml:"diagnosis,omitempty" json:"-"`
	APIVersion string              `yaml:"apiVersion"`
	Kind       string              `yaml:"kind"`
	Metadata   Metadata            `yaml:"metadata"`
	Mode       Mode                `yaml:"mode"`

	App       App        `yaml:"app"`
	Incident  *Incident  `yaml:"incident,omitempty"`
	Faults    []Fault    `yaml:"faults,omitempty"`
	Agent     *Agent     `yaml:"agent,omitempty"`
	Benchmark *Benchmark `yaml:"benchmark,omitempty"`
	Checks    []Check    `yaml:"checks"`
	// Preserve names hidden HTTP checks that must continue to pass after the
	// fault and at grading. These cannot be the incident's intended symptom.
	Preserve     []string  `yaml:"preserve,omitempty"`
	RestartProbe []string  `yaml:"restartProbe,omitempty"`
	Workload     *Workload `yaml:"workload,omitempty"`
	Limits       Limits    `yaml:"limits"`
}

type Metadata struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
}

// App says how to build and start the user's application. Exactly one of
// Build, Compose or Image must be set.
type App struct {
	Source  *sourcerepair.Config `yaml:"source,omitempty"`
	Config  *configfile.Config   `yaml:"config,omitempty"`
	Build   *Build               `yaml:"build,omitempty"`
	Compose *Compose             `yaml:"compose,omitempty"`
	Image   string               `yaml:"image,omitempty"`
	// Port is the app port; required with image, ignored otherwise.
	Port int `yaml:"port,omitempty"`

	// WritablePaths are the only places the app may write when its root
	// filesystem is read-only (Korix's default). Each becomes an empty,
	// size-capped tmpfs: it hides whatever the image has at that path, is owned
	// by root with mode 1777, and is lost on any container recreate. Image or
	// build apps only.
	WritablePaths []string `yaml:"writable_paths,omitempty"`

	// Health is how Korix knows the app is up before and after the fault.
	Health Health `yaml:"health"`
	// Data is optional. Provide it only when the app needs schema or fixtures.
	Data *Data `yaml:"data,omitempty"`
}

type Build struct {
	Context    string `yaml:"context"`
	Dockerfile string `yaml:"dockerfile,omitempty"`
	Port       int    `yaml:"port"`
}

type Compose struct {
	File    string `yaml:"file"`
	Service string `yaml:"service"` // the service that is probed and faulted
	Port    int    `yaml:"port"`
}

type Health struct {
	TCP    bool     `yaml:"-"` // controller-only for admitted nonprimary graph dependencies
	Path   string   `yaml:"path"`
	Status int      `yaml:"status,omitempty"` // default 200
	Within Duration `yaml:"within,omitempty"` // time allowed to become healthy
}

type Data struct {
	Fresh        *ackwork.Config        `yaml:"fresh,omitempty"`
	Postgres     *postgresdata.Config   `yaml:"postgres,omitempty"`
	Recovery     *sqliterecovery.Config `yaml:"recovery,omitempty"`
	Acknowledged *ackwork.Config        `yaml:"acknowledged,omitempty"`
	Seed         *dataseed.Config       `yaml:"seed,omitempty"`
	Schema       string                 `yaml:"schema,omitempty"`   // schema or migrations path
	Fixtures     string                 `yaml:"fixtures,omitempty"` // fixture path
}

// Incident references an entry in the postmortem-derived library.
type Incident struct {
	ID            string `yaml:"id"`
	Version       string `yaml:"version"`
	Target        string `yaml:"target"`
	Key           string `yaml:"key"`
	Value         string `yaml:"value"`
	ExpectedCheck string `yaml:"expectedCheck"`
}

// FaultType is the closed set of fault recipes the engine understands.
type FaultType string

const (
	FaultSQLiteTableLoss  FaultType = "sqlite_table_loss"
	FaultConfigKeyMissing FaultType = "config_key_missing"
	FaultCPUQuota         FaultType = "cpu_quota"
	FaultNetworkIsolation FaultType = "network_isolation"
	FaultNetworkBlock     FaultType = "network_block"
	FaultConfigFailure    FaultType = "config_failure"
	FaultPostgresLock     FaultType = "postgres_table_lock"
	FaultSourceOverlay    FaultType = "source_overlay"
	FaultProcessKill      FaultType = "process_kill"
	FaultResourceLimit    FaultType = "resource_limit"
	FaultDependencyDown   FaultType = "dependency_down"
)

// Fault is one injection step.
type Fault struct {
	ID     string    `yaml:"id"`
	Type   FaultType `yaml:"type"`
	Target string    `yaml:"target"` // a service name
	At     Duration  `yaml:"at,omitempty"`
	// Expect lists check IDs that must fail once the fault is in effect. It
	// states the intended symptom, so an unrelated failure is not mistaken for
	// the fault working. When no fault sets it, any failing check is accepted.
	Expect []string          `yaml:"expect,omitempty"`
	Params map[string]string `yaml:"params,omitempty"`
}

// Agent describes the agent under test. Python is the default runtime.
// AgentPhaseBounds are optional inner ceilings, never more experiment authority.
type AgentPhaseBounds struct {
	MaxCalls    int      `yaml:"maxCalls,omitempty"`
	MaxLLMCalls int      `yaml:"maxLLMCalls,omitempty"`
	Timeout     Duration `yaml:"timeout,omitempty"`
}
type AgentPhases struct {
	Diagnosis AgentPhaseBounds `yaml:"diagnosis,omitempty"`
	Repair    AgentPhaseBounds `yaml:"repair,omitempty"`
}
type Agent struct {
	Telemetry         *AgentTelemetry     `yaml:"telemetry,omitempty"`
	Phases            *AgentPhases        `yaml:"phases,omitempty"`
	ServiceConfigKeys map[string][]string `yaml:"serviceConfigKeys,omitempty"`
	Runtime           string              `yaml:"runtime"` // "python" or "command"
	Entrypoint        string              `yaml:"entrypoint"`
	Model             string              `yaml:"model,omitempty"`
	Tools             []string            `yaml:"tools"` // allowlist of tool names
	MaxSteps          int                 `yaml:"maxSteps,omitempty"`
	// VisibleEnv lists the app environment variable names whose VALUES get_env
	// may show the agent. Every other variable is listed by name only, value
	// hidden. Default-deny: a credential in an unexpected variable (a DB URL
	// with a password) stays hidden unless the scenario author opts that name in.
	VisibleEnv []string `yaml:"visibleEnv,omitempty"`
	// AllowedServices authorizes only explicit graph-service observations/restarts.
	AllowedServices []string `yaml:"allowedServices,omitempty"`
	// ServiceEnvKeys grants specific service/key writes; allowedServices alone never grants config edits.
	ServiceEnvKeys map[string][]string `yaml:"serviceEnvKeys,omitempty"`
	// Task is the symptom statement the agent receives, written by the
	// scenario author. Korix never derives it from faults, checks or the
	// baseline, so it cannot leak them on its own; the author must not put the
	// fault or the grading criteria in it. Empty uses DefaultAgentTask.
	Task string `yaml:"task,omitempty"`
	// Build makes the agent's container image from a project directory that
	// holds a Dockerfile. The agent only ever runs in a container, never on the
	// host. For runtime "command", Entrypoint is the command to run in it,
	// split on spaces and run without a shell.
	Build *AgentBuild `yaml:"build,omitempty"`
	// LLM configures the model the agent may reach through the llm tool. The
	// agent container has no network: Korix calls the endpoint on its behalf,
	// so the agent can neither see the key nor choose another endpoint. Only
	// the NAME of the key's environment variable is stored here.
	LLM *AgentLLM `yaml:"llm,omitempty"`
}

// AgentLLM names the operator-chosen model endpoint for the llm tool.
type NativeMessages struct {
	ContextTokens       int     `yaml:"contextTokens"`
	MaxOutputTokens     int     `yaml:"maxOutputTokens"`
	CacheWritePricePerM float64 `yaml:"cacheWritePricePerM"`
	RawQuery            string  `yaml:"rawQuery"`
	Beta                string  `yaml:"beta"`
	Version             string  `yaml:"version"`
}
type AgentLLM struct {
	NativeMessages *NativeMessages `yaml:"nativeMessages,omitempty"`

	// RunScope is explicit operator configuration, not owner authorization.
	// Empty/developer-test preserves legacy safety ceilings. operator-run needs
	// explicit reviewed model bounds and aggregate allowances; no spend defaults.
	RunScope             string `yaml:"runScope,omitempty"`
	ModelContextTokens   int    `yaml:"modelContextTokens,omitempty"`
	ModelMaxOutputTokens int    `yaml:"modelMaxOutputTokens,omitempty"`

	// ProductProfile maps documented client controls, never spending authority.
	ProductProfile string `yaml:"productProfile,omitempty"`

	// NativeEnvelope opts into full Codex/Gemini context: 64KiB initial,128KiB history.
	// Does not increase any spending, token, call or time allowance.
	NativeEnvelope string `yaml:"nativeEnvelope,omitempty"`

	// MaxTotalTokens caps aggregate input+output tokens, not per-reply tokens.
	// Zero keeps the conservative legacy derived allowance; it is never
	// inferred to authorize a larger total.
	MaxTotalTokens int `yaml:"maxTotalTokens,omitempty"`

	ReasoningEffort string `yaml:"reasoningEffort,omitempty"` // empty: provider default; none: thinking off

	Endpoint  string `yaml:"endpoint"` // https chat-completions URL
	Model     string `yaml:"model"`
	KeyEnv    string `yaml:"keyEnv"`              // env var NAME in the Korix process
	MaxCalls  int    `yaml:"maxCalls,omitempty"`  // llm calls per run (default 20)
	MaxTokens int    `yaml:"maxTokens,omitempty"` // reply cap per call (default 512)
	// Cost guard, all required. Prices are USD per million tokens for this
	// model and provider, copied from the provider's page by the operator;
	// Korix cannot verify them. MaxCostUSD caps the whole run.
	InPricePerM  float64 `yaml:"inPricePerM"`
	OutPricePerM float64 `yaml:"outPricePerM"`
	MaxCostUSD   float64 `yaml:"maxCostUSD"`
	// Provider optionally pins routing to one provider slug (OpenRouter).
	Provider string `yaml:"provider,omitempty"`
}

// AgentBuild is a docker build context for the agent image.
type AgentBuild struct {
	Context    string `yaml:"context"`
	Dockerfile string `yaml:"dockerfile,omitempty"`
}

// DefaultAgentTask is given to the agent when a scenario sets no task.
const DefaultAgentTask = "The application is not working correctly. Investigate with the tools you have, repair it, then call submit."

// MaxTaskBytes bounds agent.task.
const MaxTaskBytes = 2000

// AgentTask returns the task text for the agent.
func (a *Agent) AgentTask() string {
	if a == nil || a.Task == "" {
		return DefaultAgentTask
	}
	return a.Task
}

// Benchmark compares agent variants under one scenario.
type Benchmark struct {
	Variants []Variant `yaml:"variants"`
	Repeats  int       `yaml:"repeats,omitempty"`
	// Control, when true, also runs the fault with no agent so autonomous
	// recovery can be separated from the agent's contribution.
	Control bool `yaml:"control,omitempty"`
}

type Variant struct {
	Name  string `yaml:"name"`
	Model string `yaml:"model,omitempty"`
	// Env holds non-secret settings. Secrets are never stored in the file.
	Env map[string]string `yaml:"env,omitempty"`
}

// CheckType is the closed set of check kinds.
type CheckType string

const (
	CheckHTTP    CheckType = "http"
	CheckCommand CheckType = "command"
)

// Check is a hidden verification. The agent never sees checks.
type Check struct {
	MaxElapsed Duration  `yaml:"maxElapsed,omitempty"`
	Target     string    `yaml:"target,omitempty"` // empty: primary; explicit service resolved by runtime preflight
	ID         string    `yaml:"id"`
	Type       CheckType `yaml:"type"`
	Weight     float64   `yaml:"weight,omitempty"` // default 1
	// http
	Path        string       `yaml:"path,omitempty"`
	Status      int          `yaml:"status,omitempty"`
	Body        string       `yaml:"bodyContains,omitempty"`
	JSONEquals  string       `yaml:"jsonEquals,omitempty"`
	JSONRecords *JSONRecords `yaml:"jsonRecords,omitempty"`
	// command: must be executed inside the target service's sandbox by the
	// backend, never on the host and never with agent-controlled input.
	Run string `yaml:"run,omitempty"`
	// Sustain is how long the check must keep passing.
	Sustain Duration `yaml:"sustain,omitempty"`
}

// JSONRecords is an explicit independent data oracle, not an agent claim.
type JSONRecords struct {
	Keys            []string `yaml:"keys"`
	Expected        string   `yaml:"expected"`
	AllowAdditional bool     `yaml:"allowAdditional,omitempty"`
}

// Limits bound each phase so a stuck phase cannot hang a run.
type Limits struct {
	Setup Duration `yaml:"setup"`
	Agent Duration `yaml:"agent,omitempty"`
	// Manifest is how long to wait after injection for at least one check to
	// fail, proving the fault had an effect. Defaults to 30s. Agent modes only.
	Manifest Duration `yaml:"manifest,omitempty"`
	Grade    Duration `yaml:"grade"`
	Teardown Duration `yaml:"teardown,omitempty"`
}

// Duration is a time.Duration that unmarshals from strings like "90s".
type Duration struct{ time.Duration }

// FaultsInOrder returns the faults sorted by injection time. Faults with the
// same time keep their file order.
func (s *Scenario) FaultsInOrder() []Fault {
	out := append([]Fault(nil), s.Faults...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Duration < out[j].At.Duration })
	return out
}

// ExpectedFailures returns the sorted, de-duplicated check IDs that faults
// expect to fail. Empty means no fault stated an expected symptom.
func (s *Scenario) ExpectedFailures() []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range s.Faults {
		for _, id := range f.Expect {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Workload is low-rate, bounded application traffic at stage boundaries.
// Selected checks are hidden, read-only HTTP requests, not agent tools.
type Workload struct {
	DuringRepair     bool     `yaml:"duringRepair,omitempty"`
	MaxDuringSamples int      `yaml:"maxDuringSamples,omitempty"`
	Checks           []string `yaml:"checks"`
	Samples          int      `yaml:"samples"`
	Interval         Duration `yaml:"interval"`
}

// Stability repeats independent constraints after successful repair/restart.
type Stability struct {
	Samples  int      `yaml:"samples"`
	Interval Duration `yaml:"interval"`
}

type AgentTelemetry struct {
	PrometheusService string `yaml:"prometheusService,omitempty"`
	JaegerService     string `yaml:"jaegerService,omitempty"`
}
