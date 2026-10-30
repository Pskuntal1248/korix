package scenario

import (
	"fmt"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"math"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Problem is one validation failure with the field it belongs to.
type Problem struct {
	Field string
	Msg   string
}

func (p Problem) Error() string { return p.Field + ": " + p.Msg }

// ValidationError carries every problem found, not only the first.
type ValidationError struct{ Problems []Problem }

func (e *ValidationError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "scenario is invalid (%d problem", len(e.Problems))
	if len(e.Problems) != 1 {
		b.WriteString("s")
	}
	b.WriteString(")")
	for _, p := range e.Problems {
		b.WriteString("\n  - " + p.Error())
	}
	return b.String()
}

var nameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

var knownFaults = map[FaultType]bool{FaultPostgresLock: true, FaultSQLiteTableLoss: true, FaultConfigKeyMissing: true,
	FaultCPUQuota: true, FaultNetworkIsolation: true, FaultNetworkBlock: true, FaultConfigFailure: true, FaultSourceOverlay: true,
	FaultProcessKill: true, FaultResourceLimit: true, FaultDependencyDown: true,
}

// ProcessKillModes are the accepted params.mode values for process_kill.
// crash (the default) is an immediate SIGKILL. graceful is a timed shutdown:
// the container's configured stop signal, then SIGKILL after params.grace.
var ProcessKillModes = map[string]bool{"crash": true, "graceful": true}

// Bounds for params.grace (graceful mode).
const (
	MinGrace     = time.Second
	MaxGrace     = 120 * time.Second
	DefaultGrace = 10 * time.Second
)

func validateProcessKill(p string, f Fault, add func(string, string, ...any)) {
	mode := f.Params["mode"]
	if mode != "" && !ProcessKillModes[mode] {
		add(p+".params.mode", "must be crash or graceful (got %q); crash is the default", mode)
	}
	if g, ok := f.Params["grace"]; ok {
		if mode != "graceful" {
			add(p+".params.grace", "only applies with mode: graceful")
			return
		}
		d, err := time.ParseDuration(g)
		if err != nil || d < MinGrace || d > MaxGrace {
			add(p+".params.grace", "must be a duration between %s and %s (got %q); default %s", MinGrace, MaxGrace, g, DefaultGrace)
		}
	}
}

// ConfigSource says where a config_failure changes the setting: a container
// environment variable ("env") or a key in a project file ("file"). It is
// params.source when set, else "file" when params.file is given, else "env".
func (f Fault) ConfigSource() string {
	if v := f.Params["source"]; v != "" {
		return v
	}
	if f.Params["file"] != "" {
		return "file"
	}
	return "env"
}

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func validateConfigFailure(p string, f Fault, add func(string, string, ...any)) {
	if v := f.Params["source"]; v != "" && v != "env" && v != "file" {
		add(p+".params.source", "must be env or file (got %q)", v)
		return
	}
	switch f.ConfigSource() {
	case "env":
		if f.Params["file"] != "" {
			add(p+".params.file", "not allowed with source: env")
		}
		if k := f.Params["key"]; k != "" && !envNameRe.MatchString(k) {
			add(p+".params.key", "must be a valid environment variable name (got %q)", k)
		}
	case "file":
		if f.Params["file"] == "" {
			add(p+".params.file", "is required for config_failure with source: file")
		}
	}
}

// requiredParams lists the params each fault recipe needs.
var requiredParams = map[FaultType][]string{
	FaultPostgresLock:   {"table"},
	FaultNetworkBlock:   {"to"},
	FaultConfigFailure:  {"key", "value"},
	FaultSourceOverlay:  {"file", "patch"},
	FaultResourceLimit:  {"memory"},
	FaultDependencyDown: {"dependency"},
}

// Tools an agent may be given. Anything else is rejected so a scenario cannot
// quietly hand the agent a way to reach the controller.
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var allowedTools = map[string]bool{"get_alerts": true, "wait_tool": true, "get_service_env": true, "get_service_config": true, "get_metrics": true, "get_traces": true, "get_services": true, "get_operations": true, "get_dependency_graph": true, "benchmark_status": true, "app_metrics": true, "app_status": true,
	"submit_diagnosis": true, "shell": true, "read_file": true, "write_file": true,
	"logs": true, "http_get": true, "submit": true,
	"get_env": true, "set_env": true, "llm": true,
	"postgres_lock_status": true, "release_postgres_lock": true, "replay_acknowledged_work": true, "restore_sqlite_backup": true, "set_service_config": true, "restore_service_cpu": true, "reconnect_service": true, "service_http_get": true, "set_service_env": true, "read_source": true, "write_source": true, "rebuild_app": true, "service_metrics": true, "service_logs": true, "service_status": true, "restart_service": true, "restart_app": true, // admitted runtime capability; not a live-proof claim
}

// ValidTool reports whether the scenario validator accepts a tool name.
func ValidTool(name string) bool { return allowedTools[name] }

// Validate checks the scenario and returns a *ValidationError listing every
// problem, or nil.
func (s *Scenario) Validate() error {
	var ps []Problem
	add := func(field, format string, a ...any) {
		ps = append(ps, Problem{field, fmt.Sprintf(format, a...)})
	}

	if len(s.RestartProbe) > 4 {
		add("restartProbe", "at most four unique declared services")
	}
	seenProbe := map[string]bool{}
	for _, id := range s.RestartProbe {
		if !idRe.MatchString(id) || seenProbe[id] {
			add("restartProbe", "invalid or duplicate service")
		}
		seenProbe[id] = true
		if s.App.Compose == nil && id != "app" {
			add("restartProbe", "single runtime only supports app")
		}
	}
	if len(s.RestartProbe) > 0 && s.Mode.WithoutAgent() {
		add("restartProbe", "requires an agent repair mode")
	}
	if s.Diagnosis != nil {
		if diagnosis.Valid(s.Diagnosis.Component, s.Diagnosis.Cause) != nil {
			add("diagnosis", "bounded exact component/cause labels required")
		}
		found := false
		if s.Agent != nil {
			for _, tool := range s.Agent.Tools {
				found = found || tool == "submit_diagnosis"
			}
		}
		if s.Mode.WithoutAgent() || !found {
			add("diagnosis", "requires agent submit_diagnosis tool")
		}
	}
	if s.App.Data != nil && s.App.Data.Recovery != nil && (s.App.Data.Seed == nil || s.App.Compose == nil) {
		add("app.data.recovery", "requires explicit seeded graph")
	}
	if s.App.Data != nil && s.App.Data.Fresh != nil {
		f := s.App.Data.Fresh
		if s.App.Data.Postgres == nil || s.App.Compose == nil || s.App.Data.Acknowledged == nil || s.App.Data.Acknowledged.Timing == "after-repair" || s.App.Data.Recovery != nil || f.Timing != "after-repair" || f.IntervalMS != 0 || s.Mode.WithoutAgent() {
			add("app.data.fresh", "requires PG graph, original ACK timing, after-repair fresh timing and no recovery")
		}
		if e := ackwork.ValidateFreshRead(*f); e != nil {
			add("app.data.fresh.read_path", "%s", e.Error())
		}
		restart := false
		for _, id := range s.RestartProbe {
			restart = restart || (s.App.Data.Postgres != nil && id == s.App.Data.Postgres.Service)
		}
		if !restart {
			add("app.data.fresh", "data service restart required")
		}
	}
	if s.App.Data != nil && s.App.Data.Acknowledged != nil {
		interval := s.App.Data.Acknowledged.IntervalMS
		if interval != 0 && (s.App.Data.Acknowledged.Timing != "during-repair" || interval < 100 || interval > 5000) {
			add("app.data.acknowledged.interval_ms", "requires during-repair and100..5000")
		}
		timing := s.App.Data.Acknowledged.Timing
		if timing != "" && timing != "after-fault" && timing != "during-repair" && timing != "after-repair" {
			add("app.data.acknowledged.timing", "must be omitted, after-fault, during-repair or after-repair")
		}
		if timing == "after-repair" {
			if e := ackwork.ValidateFreshRead(*s.App.Data.Acknowledged); e != nil {
				add("app.data.acknowledged.read_path", "%s", e.Error())
			}
			dataService := ""
			if s.App.Data.Postgres != nil {
				dataService = s.App.Data.Postgres.Service
			} else if s.App.Data.Seed != nil {
				dataService = s.App.Data.Seed.Service
			}
			restartData := false
			for _, id := range s.RestartProbe {
				restartData = restartData || id == dataService
			}
			if s.Mode == ModeResilience || !restartData {
				add("app.data.acknowledged.timing", "after-repair requires agent repair and data-service restart probe")
			}
		}
		if timing != "" && s.App.Data.Recovery != nil {
			add("app.data.acknowledged.timing", "cannot combine with snapshot recovery")
		}
	}
	if s.App.Data != nil && s.App.Data.Acknowledged != nil && ((s.App.Data.Seed == nil && s.App.Data.Postgres == nil) || s.App.Compose == nil) {
		add("app.data.acknowledged", "requires explicit graph seed")
	}
	if s.App.Config != nil && s.App.Compose == nil {
		add("app.config", "requires graph runtime")
	}
	if s.Agent != nil {
		for service, keys := range s.Agent.ServiceConfigKeys {
			if !idRe.MatchString(service) || len(keys) < 1 || len(keys) > 64 {
				add("agent.serviceConfigKeys", "bounded explicit key scope required")
			}
			seen := map[string]bool{}
			for _, key := range keys {
				if !envNameRe.MatchString(key) || LooksSecretKey(key) || seen[key] {
					add("agent.serviceConfigKeys", "invalid/secret/duplicate key")
				}
				seen[key] = true
			}
		}
	}
	if s.APIVersion != APIVersion {
		add("apiVersion", "must be %q, got %q", APIVersion, s.APIVersion)
	}
	if s.Kind != Kind {
		add("kind", "must be %q, got %q", Kind, s.Kind)
	}
	if !nameRe.MatchString(s.Metadata.Name) {
		add("metadata.name", "must be lowercase letters, digits and dashes (got %q)", s.Metadata.Name)
	}

	switch s.Mode {
	case ModeIncidentLibrary, ModeCustomFault, ModeBenchmark, ModeResilience, ModeBaseline:
	case "":
		add("mode", "is required (incident_library, custom_fault, benchmark, resilience or baseline)")
	default:
		add("mode", "unknown mode %q", s.Mode)
	}

	s.validateApp(add)
	services := s.serviceNames()

	s.validateFaults(add, services)
	s.validateAgent(add)
	s.validateChecks(add)
	if v := s.Stability; v != nil {
		if s.Mode.WithoutAgent() {
			add("stability", "requires repair mode")
		}
		if v.Samples < 2 || v.Samples > 10 {
			add("stability.samples", "must be2..10")
		}
		if v.Interval.Duration < time.Second || v.Interval.Duration > 5*time.Second || time.Duration(v.Samples-1)*v.Interval.Duration > 20*time.Second {
			add("stability.interval", "must be1s..5s with at most20s total spacing")
		}
		if s.Limits.Grade.Duration <= time.Duration(v.Samples-1)*v.Interval.Duration {
			add("stability", "grade limit must exceed observation spacing")
		}
	}
	if w := s.Workload; w != nil {
		if w.DuringRepair {
			if w.MaxDuringSamples < 2 || w.MaxDuringSamples > 120 {
				add("workload.maxDuringSamples", "must be2..120 for duringRepair")
			}
		} else if w.MaxDuringSamples != 0 {
			add("workload.maxDuringSamples", "requires duringRepair")
		}
		if w.Samples < 2 || w.Samples > 10 {
			add("workload.samples", "must be2..10")
		}
		if w.Interval.Duration < time.Second || w.Interval.Duration > 5*time.Second || time.Duration(w.Samples-1)*w.Interval.Duration > 20*time.Second {
			add("workload.interval", "must be1s..5s and total spacing at most20s")
		}
		if len(w.Checks) == 0 || len(w.Checks) > 4 {
			add("workload.checks", "must select1..4 hidden HTTP checks")
		}
		seen := map[string]bool{}
		for _, id := range w.Checks {
			if seen[id] {
				add("workload.checks", "duplicate check %q", id)
			}
			seen[id] = true
			found := false
			for _, c := range s.Checks {
				if c.ID == id {
					found = true
					if c.Type != CheckHTTP {
						add("workload.checks", "%q must be HTTP", id)
					}
				}
			}
			if !found {
				add("workload.checks", "unknown check %q", id)
			}
		}
	}
	preserved := map[string]bool{}
	expected := s.ExpectedFailures()
	if s.Incident != nil {
		expected = append(expected, s.Incident.ExpectedCheck)
	}
	for i, id := range s.Preserve {
		if preserved[id] {
			add(fmt.Sprintf("preserve[%d]", i), "duplicate check %q", id)
		}
		preserved[id] = true
		found := false
		for _, c := range s.Checks {
			if c.ID == id {
				found = true
				if c.Type != CheckHTTP {
					add(fmt.Sprintf("preserve[%d]", i), "preservation currently requires a bounded HTTP check")
				}
			}
		}
		if !found {
			add(fmt.Sprintf("preserve[%d]", i), "unknown check %q", id)
		}
		for _, e := range expected {
			if id == e {
				add(fmt.Sprintf("preserve[%d]", i), "cannot preserve the intended failing symptom %q", id)
			}
		}
	}

	if s.Limits.Setup.Duration <= 0 {
		add("limits.setup", "is required and must be greater than 0")
	}
	if s.Limits.Grade.Duration <= 0 {
		add("limits.grade", "is required and must be greater than 0")
	}
	if s.Limits.Manifest.Duration < 0 {
		add("limits.manifest", "must not be negative")
	}
	if !s.Mode.WithoutAgent() && s.Limits.Agent.Duration <= 0 && s.Mode != "" {
		add("limits.agent", "is required when an agent runs")
	}

	if len(ps) == 0 {
		return nil
	}
	return &ValidationError{Problems: ps}
}

func (s *Scenario) serviceNames() map[string]bool {
	m := map[string]bool{}
	switch {
	case s.App.Compose != nil && s.App.Compose.Service != "":
		m[s.App.Compose.Service] = true
	case s.App.Build != nil, s.App.Image != "":
		m["app"] = true
	}
	return m
}

// safeRelPath reports whether p is a relative path that stays inside the
// scenario directory.
func safeRelPath(p string) bool {
	if p == "" || path.IsAbs(p) || strings.Contains(p, `\`) {
		return false
	}
	c := path.Clean(p)
	return c != ".." && !strings.HasPrefix(c, "../")
}

func validPort(p int) bool { return p >= 1 && p <= 65535 }

func (s *Scenario) validateApp(add func(string, string, ...any)) {
	n := 0
	if s.App.Build != nil {
		n++
	}
	if s.App.Compose != nil {
		n++
	}
	if s.App.Image != "" {
		n++
	}
	if n != 1 {
		add("app", "set exactly one of build, compose or image (found %d)", n)
	}
	if b := s.App.Build; b != nil {
		if !safeRelPath(b.Context) {
			add("app.build.context", "must be a relative path inside the project (got %q)", b.Context)
		}
		if b.Dockerfile != "" && !safeRelPath(b.Dockerfile) {
			add("app.build.dockerfile", "must be a relative path inside the project (got %q)", b.Dockerfile)
		}
		if !validPort(b.Port) {
			add("app.build.port", "must be between 1 and 65535")
		}
	}
	if c := s.App.Compose; c != nil {
		if !safeRelPath(c.File) {
			add("app.compose.file", "must be a relative path inside the project (got %q)", c.File)
		}
		if c.Service == "" {
			add("app.compose.service", "is required: name the service to probe and fault")
		}
		if !validPort(c.Port) {
			add("app.compose.port", "must be between 1 and 65535")
		}
	}
	if s.App.Image != "" && !validPort(s.App.Port) {
		add("app.port", "is required with image and must be between 1 and 65535")
	}
	if s.App.Image == "" && s.App.Port != 0 {
		add("app.port", "only valid with image; build and compose set their own port")
	}
	s.validateWritablePaths(add)
	if !strings.HasPrefix(s.App.Health.Path, "/") {
		add("app.health.path", "must start with / (got %q)", s.App.Health.Path)
	}
	if d := s.App.Data; d != nil {
		if d.Schema != "" && !safeRelPath(d.Schema) {
			add("app.data.schema", "must be a relative path inside the project")
		}
		if d.Fixtures != "" && !safeRelPath(d.Fixtures) {
			add("app.data.fixtures", "must be a relative path inside the project")
		}
		if d.Seed != nil {
			if s.App.Compose == nil || d.Schema != "" || d.Fixtures != "" {
				add("app.data.seed", "only explicit graph seed without legacy schema/fixtures is supported")
			}
			if !safeRelPath(d.Seed.Fixture) {
				add("app.data.seed.fixture", "must be project relative")
			}
		}
		if d.Postgres != nil {
			if s.App.Compose == nil || d.Seed != nil || d.Recovery != nil || d.Schema != "" || d.Fixtures != "" {
				add("app.data.postgres", "only explicit graph PostgreSQL without SQLite/legacy data supported")
			}
			if !safeRelPath(d.Postgres.Fixture) {
				add("app.data.postgres.fixture", "must be project relative")
			}
		}
		if d.Seed == nil && d.Postgres == nil && d.Schema == "" && d.Fixtures == "" {
			add("app.data", "remove it or set schema or fixtures; data is only needed when the app needs it")
		}
	}
}

func (s *Scenario) validateFaults(add func(string, string, ...any), services map[string]bool) {
	switch s.Mode {
	case ModeIncidentLibrary:
		if s.Incident == nil || s.Incident.ID == "" {
			add("incident.id", "is required in incident_library mode")
		} else if !idRe.MatchString(s.Incident.ID) {
			add("incident.id", "invalid id %q", s.Incident.ID)
		}
		if len(s.Faults) > 0 {
			add("faults", "not allowed in incident_library mode; the incident defines the faults")
		}
		if _, _, err := s.ResolveIncident(); err != nil {
			add("incident", "%v", err)
		}
		return
	case ModeCustomFault, ModeBenchmark, ModeResilience:
		if s.Incident != nil {
			add("incident", "only valid in incident_library mode")
		}
		if len(s.Faults) == 0 {
			add("faults", "at least one fault is required in %s mode", s.Mode)
		}
	case ModeBaseline:
		if s.Incident != nil {
			add("incident", "only valid in incident_library mode")
		}
		if len(s.Faults) > 0 {
			add("faults", "not allowed in baseline mode; use resilience mode to measure under a fault")
		}
		return
	}
	if e := RuntimeFaultCombinations(s.Faults); e != nil {
		add("faults", "%v", e)
	}
	checkIDs := map[string]bool{}
	for _, c := range s.Checks {
		checkIDs[c.ID] = true
	}
	seen := map[string]bool{}
	for i, f := range s.Faults {
		p := fmt.Sprintf("faults[%d]", i)
		if !idRe.MatchString(f.ID) {
			add(p+".id", "invalid id %q", f.ID)
		} else if seen[f.ID] {
			add(p+".id", "duplicate id %q", f.ID)
		}
		seen[f.ID] = true
		if !knownFaults[f.Type] {
			add(p+".type", "unknown fault type %q", f.Type)
			continue
		}
		if s.App.Compose != nil && !idRe.MatchString(f.Target) {
			add(p+".target", "must be declared service ID")
		}
		if s.App.Compose == nil && len(services) > 0 && !services[f.Target] {
			add(p+".target", "service %q does not exist (known: %s)", f.Target, keys(services))
		}
		for j, id := range f.Expect {
			if !checkIDs[id] {
				add(fmt.Sprintf("%s.expect[%d]", p, j), "no check with id %q (known: %s)", id, keys(checkIDs))
			}
		}
		for _, k := range requiredParams[f.Type] {
			if f.Params[k] == "" {
				add(p+".params."+k, "is required for %s", f.Type)
			}
		}
		if f.Type == FaultPostgresLock {
			if s.Stability == nil || s.Stability.Samples < 5 || s.Stability.Interval.Duration < 2*time.Second || time.Duration(s.Stability.Samples-1)*s.Stability.Interval.Duration < 8*time.Second {
				add(p, "lock adapter requires at least five stability samples across at least8s")
			}
			if s.App.Data == nil || s.App.Data.Postgres == nil || s.App.Compose == nil || f.Target != s.App.Data.Postgres.Service || len(s.Faults) != 1 || len(f.Params) != 1 || !idRe.MatchString(f.Params["table"]) {
				add(p, "one declared PostgreSQL table lock required")
			}
			if s.App.Data != nil && (s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing != "" || s.App.Data.Fresh != nil && s.App.Data.Acknowledged == nil) {
				add(p, "lock writes require original accepted work before the fault; no fault-time writes")
			}
			if s.Limits.Agent.Duration <= 0 || s.Limits.Grade.Duration <= 0 || s.Limits.Agent.Duration > 90*time.Second || s.Limits.Grade.Duration > 30*time.Second {
				add(p, "lock adapter requires agent at most90s and grade at most30s")
			}
		}
		if f.Type == FaultSQLiteTableLoss {
			if len(f.Params) != 0 {
				add(p+".params", "sqlite_table_loss accepts no caller SQL/table/path parameters")
			}
			for _, other := range s.Faults {
				if other.ID != f.ID {
					add(p, "SQLite table-loss requires one isolated fault")
				}
			}
		}
		if f.Type == FaultConfigKeyMissing {
			if len(f.Params) != 1 || !envNameRe.MatchString(f.Params["key"]) || LooksSecretKey(f.Params["key"]) {
				add(p+".params", "config_key_missing needs exactly one non-secret declared key")
			}
		}
		if f.Type == FaultCPUQuota {
			for _, other := range s.Faults {
				if other.ID != f.ID && other.Target == f.Target {
					add(p, "CPU fault cannot combine with another fault on the same target")
				}
			}
			if _, e := CPUQuota(f); e != nil {
				add(p+".params", "cpu_quota needs only cpu in0.01..64 with at most two decimals")
			}
		}
		if f.Type == FaultNetworkIsolation && len(f.Params) != 0 {
			add(p+".params", "network_isolation accepts no network/host/directional parameters")
		}
		if f.Type == FaultProcessKill {
			validateProcessKill(p, f, add)
		}
		if f.Type == FaultConfigFailure {
			validateConfigFailure(p, f, add)
		}
		if f.Type == FaultSourceOverlay || f.Type == FaultConfigFailure {
			if f.Params["file"] != "" && !safeRelPath(f.Params["file"]) {
				add(p+".params.file", "must be a relative path inside the project")
			}
		}
	}
}

func (s *Scenario) validateAgent(add func(string, string, ...any)) {
	needsAgent := s.Mode == ModeIncidentLibrary || s.Mode == ModeCustomFault || s.Mode == ModeBenchmark
	switch {
	case s.Mode == ModeResilience && s.Agent != nil:
		add("agent", "not allowed in resilience mode; no agent runs")
	case needsAgent && s.Mode != ModeBenchmark && s.Agent == nil:
		add("agent", "is required in %s mode", s.Mode)
	}
	if s.Mode == ModeBenchmark && s.Agent == nil {
		add("agent", "is required in benchmark mode: it is the base all variants share")
	}
	if a := s.Agent; a != nil {
		if a.Phases != nil {
			for name, bound := range map[string]AgentPhaseBounds{"diagnosis": a.Phases.Diagnosis, "repair": a.Phases.Repair} {
				if bound.MaxCalls < 0 || bound.MaxCalls > 1000 || bound.MaxLLMCalls < 0 || bound.MaxLLMCalls > 200 || bound.Timeout.Duration < 0 || bound.Timeout.Duration > time.Hour {
					add("agent.phases."+name, "invalid inner call/model/time bounds")
				}
			}
			if s.Diagnosis == nil && a.Phases.Diagnosis != (AgentPhaseBounds{}) {
				add("agent.phases.diagnosis", "requires declared diagnosis workflow")
			}
		}
		if a.Runtime != "python" && a.Runtime != "command" {
			add("agent.runtime", "must be python or command (got %q)", a.Runtime)
		}
		if !safeRelPath(a.Entrypoint) && a.Runtime == "python" {
			add("agent.entrypoint", "must be a relative path inside the project")
		}
		if a.Runtime == "command" && strings.TrimSpace(a.Entrypoint) == "" {
			add("agent.entrypoint", "is required")
		}
		if len(a.Tools) == 0 {
			add("agent.tools", "list at least one tool")
		}
		hasSubmit := false
		for i, t := range a.Tools {
			if !allowedTools[t] {
				add(fmt.Sprintf("agent.tools[%d]", i), "unknown tool %q (allowed: %s)", t, keys(allowedTools))
			}
			hasSubmit = hasSubmit || t == "submit"
		}
		if len(a.Tools) > 0 && !hasSubmit {
			add("agent.tools", "must include submit so the agent can end the run")
		}
		hasLLM := false
		for _, t := range a.Tools {
			hasLLM = hasLLM || t == "llm"
		}
		switch l := a.LLM; {
		case hasLLM && l == nil:
			add("agent.llm", "the llm tool needs an agent.llm block (endpoint, model, keyEnv)")
		case !hasLLM && l != nil:
			add("agent.llm", "agent.llm is set but tools does not include llm")
		case l != nil:
			if u, err := url.Parse(l.Endpoint); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
				add("agent.llm.endpoint", "must be an https URL without credentials")
			}
			if strings.TrimSpace(l.Model) == "" {
				add("agent.llm.model", "is required")
			}
			if !envName.MatchString(l.KeyEnv) {
				add("agent.llm.keyEnv", "must be the NAME of an environment variable (letters, digits, underscore), never the key itself")
			}
			if l.NativeEnvelope != "" && l.NativeEnvelope != "full-client" {
				add("agent.llm.nativeEnvelope", "must be empty or full-client; full-client does not authorize extra budget or model context")
			}
			if l.ReasoningEffort != "" && l.ReasoningEffort != "none" {
				add("agent.llm.reasoningEffort", "must be empty or none; verify the selected model supports none")
			}
			if !(l.InPricePerM > 0 && l.OutPricePerM > 0 && l.MaxCostUSD > 0) || math.IsInf(l.InPricePerM, 0) || math.IsInf(l.OutPricePerM, 0) || math.IsInf(l.MaxCostUSD, 0) {
				add("agent.llm", "inPricePerM, outPricePerM and maxCostUSD are all required and positive (the run's cost cannot be bounded otherwise)")
			}
			if n := l.NativeMessages; n != nil {
				if l.RunScope != "operator-run" || l.NativeEnvelope != "full-client" || !strings.HasPrefix(l.Model, "anthropic/claude-") || l.Provider != "Anthropic" || l.Endpoint != "https://openrouter.ai/api/v1/chat/completions" || n.ContextTokens != l.ModelContextTokens || n.MaxOutputTokens != l.ModelMaxOutputTokens || n.ContextTokens < 2 || n.ContextTokens > 10000000 || n.MaxOutputTokens < 1 || n.MaxOutputTokens >= n.ContextTokens || l.MaxTokens > n.MaxOutputTokens || n.CacheWritePricePerM <= 0 || math.IsNaN(n.CacheWritePricePerM) || math.IsInf(n.CacheWritePricePerM, 0) || len(n.Beta) > 2048 || len(n.RawQuery) > 128 || strings.ContainsAny(n.Beta+n.RawQuery+n.Version, "\r\n") || n.Version != "2023-06-01" {
					add("agent.llm.nativeMessages", "explicit reviewed operator Claude route/context/cache-price/metadata required")
				}
			}
			operatorRun := l.RunScope == "operator-run"
			if l.RunScope != "" && l.RunScope != "developer-test" && !operatorRun {
				add("agent.llm.runScope", "must be developer-test or explicit operator-run")
			}
			if operatorRun {
				if l.MaxCalls < 1 || l.MaxTotalTokens < 1 || l.MaxTokens < 1 || s.Agent.MaxSteps < 1 || s.Limits.Agent.Duration <= 0 || l.ModelContextTokens < 2 || l.ModelMaxOutputTokens < 1 || l.MaxTokens > l.ModelMaxOutputTokens || l.MaxTokens >= l.ModelContextTokens {
					add("agent.llm.runScope", "operator-run requires explicit aggregate/call/reply/step/deadline and reviewed model context/output bounds")
				}
			}
			if !operatorRun && l.MaxCostUSD > 5 {
				add("agent.llm.maxCostUSD", "above 5 USD for one run; refused as a likely mistake")
			}
			if l.MaxTotalTokens < 0 || l.MaxTotalTokens > 10000000 {
				add("agent.llm.maxTotalTokens", "must be 0..10000000 aggregate input+output tokens")
			}
			replyCeiling := 8192
			if l.ProductProfile != "" && l.ProductProfile != "sregym-mini-sre" && l.ProductProfile != "sregym-stratus" && l.ProductProfile != "sregym-codex" && l.ProductProfile != "sregym-copilot" && l.ProductProfile != "sregym-geminicli" && l.ProductProfile != "sregym-opencode" && l.ProductProfile != "sregym-claudecode" {
				add("agent.llm.productProfile", "must be empty or a mapped local client product profile; other families need mapped controls")
			}
			if l.ProductProfile != "" && l.ProductProfile != "sregym-mini-sre" {
				if s.Agent.MaxSteps < 1 || s.Agent.MaxSteps > 10000 || s.Limits.Agent.Duration <= 0 || s.Limits.Agent.Duration > 1800*time.Second || l.MaxCalls <= 0 || l.MaxTokens <= 0 || l.MaxTotalTokens <= 0 {
					add("agent.llm.productProfile", "Mapped local client profile requires explicit calls/reply/aggregate tokens/maxSteps/deadline up to1800s")
				}
			}
			if l.ProductProfile == "sregym-mini-sre" {
				if s.Agent.MaxSteps < 1 || s.Agent.MaxSteps > 10000 || s.Limits.Agent.Duration <= 0 || s.Limits.Agent.Duration > 1800*time.Second {
					add("agent.llm.productProfile", "mini-sre running profile requires explicit1-10000 maxSteps and positive agent deadline up to1800s")
				}
				replyCeiling = 65536
				if l.MaxTotalTokens <= 0 || l.MaxCalls <= 0 || l.MaxTokens <= 0 {
					add("agent.llm.productProfile", "profile requires explicit reply/call/aggregate-token limits; no implicit aggregate grant")
				}
			}
			callCeiling := 200
			if operatorRun {
				callCeiling = l.MaxCalls
				replyCeiling = l.ModelMaxOutputTokens
			}
			if l.MaxCalls < 0 || l.MaxCalls > callCeiling || l.MaxTokens < 0 || l.MaxTokens > replyCeiling {
				add("agent.llm", "maxCalls must be0-%d and maxTokens0-%d for selected product profile", callCeiling, replyCeiling)
			}
		}
		if b := a.Build; b != nil {
			if !safeRelPath(b.Context) {
				add("agent.build.context", "must be a relative path inside the project (got %q)", b.Context)
			}
			if path.Clean(b.Context) == "." {
				add("agent.build.context", "must be a subdirectory, not the project root: the agent can read its own image, so the project's other files (such as .env) must not be copied into it")
			}
			if b.Dockerfile != "" && !safeRelPath(b.Dockerfile) {
				add("agent.build.dockerfile", "must be a relative path inside the build context (got %q)", b.Dockerfile)
			}
			if a.Runtime == "python" {
				add("agent.build", "use runtime: command with a build; a python runtime means a file in the project")
			}
		}
		if len(a.Task) > MaxTaskBytes || strings.ContainsRune(a.Task, 0) {
			add("agent.task", "must be at most %d bytes of text", MaxTaskBytes)
		}
		services := map[string]bool{}
		for i, id := range a.AllowedServices {
			if !idRe.MatchString(id) || services[id] {
				add(fmt.Sprintf("agent.allowedServices[%d]", i), "must be unique service IDs")
			}
			services[id] = true
		}
		if a.Telemetry != nil {
			for _, id := range []string{a.Telemetry.PrometheusService, a.Telemetry.JaegerService} {
				if id != "" && (s.App.Compose == nil || !services[id]) {
					add("agent.telemetry", "telemetry must select explicitly allowed run-owned graph services")
				}
			}
		}
		for _, tool := range a.Tools {
			if (tool == "get_metrics" || tool == "get_alerts") && (a.Telemetry == nil || a.Telemetry.PrometheusService == "") {
				add("agent.telemetry", "get_metrics requires fixed Prometheus service")
			}
			if (tool == "get_traces" || tool == "get_services" || tool == "get_operations" || tool == "get_dependency_graph") && (a.Telemetry == nil || a.Telemetry.JaegerService == "") {
				add("agent.telemetry", "Jaeger tool requires fixed Jaeger service")
			}
		}
		for _, tool := range a.Tools {
			if (tool == "get_service_env" || tool == "get_service_config" || tool == "postgres_lock_status" || tool == "release_postgres_lock" || tool == "replay_acknowledged_work" || tool == "restore_sqlite_backup" || tool == "set_service_config" || tool == "restore_service_cpu" || tool == "reconnect_service" || tool == "service_http_get" || tool == "set_service_env" || tool == "service_metrics" || tool == "service_logs" || tool == "service_status" || tool == "restart_service") && (s.App.Compose == nil || len(a.AllowedServices) == 0) {
				add("agent.allowedServices", "graph service tools need explicit allowedServices")
			}
		}
		for id, keys := range a.ServiceEnvKeys {
			if !services[id] || len(keys) == 0 {
				add("agent.serviceEnvKeys", "service must be explicitly allowed and have writable keys")
			}
			seen := map[string]bool{}
			for _, k := range keys {
				if !envKeyRe.MatchString(k) || looksSecret(k) || strings.HasPrefix(strings.ToUpper(k), "KORIX_") || seen[k] {
					add("agent.serviceEnvKeys", "keys must be unique non-secret non-reserved environment names")
				}
				seen[k] = true
			}
		}
		for _, tool := range a.Tools {
			if (tool == "set_service_env" || tool == "get_service_env") && len(a.ServiceEnvKeys) == 0 {
				add("agent.serviceEnvKeys", "set_service_env needs explicit service/key write scope")
			}
		}
		for i, k := range a.VisibleEnv {
			f := fmt.Sprintf("agent.visibleEnv[%d]", i)
			switch {
			case !envKeyRe.MatchString(k):
				add(f, "must be an environment variable name like APP_MODE (got %q)", k)
			case looksSecret(k):
				add(f, "%q looks like a credential and cannot be shown to the agent", k)
			case strings.HasPrefix(k, "KORIX_"):
				add(f, "KORIX_ variables are reserved")
			}
		}
		if a.MaxSteps < 0 {
			add("agent.maxSteps", "must not be negative")
		}
	}

	b := s.Benchmark
	switch {
	case s.Mode == ModeBenchmark && b == nil:
		add("benchmark", "is required in benchmark mode")
	case s.Mode != ModeBenchmark && b != nil:
		add("benchmark", "only valid in benchmark mode")
	}
	if b != nil {
		if len(b.Variants) < 2 {
			add("benchmark.variants", "need at least 2 variants to compare (got %d)", len(b.Variants))
		}
		seen := map[string]bool{}
		for i, v := range b.Variants {
			p := fmt.Sprintf("benchmark.variants[%d]", i)
			if !idRe.MatchString(v.Name) {
				add(p+".name", "invalid name %q", v.Name)
			} else if seen[v.Name] {
				add(p+".name", "duplicate name %q", v.Name)
			}
			seen[v.Name] = true
			for k, val := range v.Env {
				switch {
				case looksSecret(k) && !envRefRe.MatchString(val):
					add(p+".env."+k, "this name looks like a credential: use a reference such as ${%s} instead of a literal value", k)
				case literalSecret(val):
					add(p+".env."+k, "value looks like a credential; use a ${NAME} reference instead")
				}
			}
		}
		if b.Repeats < 0 || b.Repeats > 100 {
			add("benchmark.repeats", "must be between 0 and 100")
		}
	}
}

// envRefRe matches ${NAME}: a reference resolved from the controller's
// environment at run time, never stored in the file.
var envRefRe = regexp.MustCompile(`^\$\{[A-Z_][A-Z0-9_]*\}$`)

// literalSecret is a best-effort screen for well-known credential shapes. It
// is not credential protection: it will miss secrets and is only a guard
// against pasting one into a file by accident.
func literalSecret(v string) bool {
	for _, p := range []string{"sk-", "ghp_", "gho_", "github_pat_", "AKIA", "xoxb-", "xoxp-", "AIza"} {
		if strings.HasPrefix(v, p) && len(v) >= 16 {
			return true
		}
	}
	return strings.Contains(v, "-----BEGIN") && strings.Contains(v, "PRIVATE KEY")
}

func looksSecret(k string) bool {
	k = strings.ToUpper(k)
	for _, w := range []string{"KEY", "SECRET", "TOKEN", "PASSWORD", "PASSWD"} {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

func (s *Scenario) validateChecks(add func(string, string, ...any)) {
	if len(s.Checks) == 0 {
		add("checks", "at least one check is required; the fix must be verified by app behavior")
	}
	seen := map[string]bool{}
	for i, c := range s.Checks {
		p := fmt.Sprintf("checks[%d]", i)
		if c.Target != "" {
			if !idRe.MatchString(c.Target) {
				add(p+".target", "must be a service ID")
			}
			if s.App.Compose == nil && c.Target != "app" {
				add(p+".target", "single-container check target must be app")
			}
		}

		if !idRe.MatchString(c.ID) {
			add(p+".id", "invalid id %q", c.ID)
		} else if seen[c.ID] {
			add(p+".id", "duplicate id %q", c.ID)
		}
		seen[c.ID] = true
		if c.Weight < 0 {
			add(p+".weight", "must not be negative")
		}
		if c.MaxElapsed.Duration < 0 || c.MaxElapsed.Duration > 30*time.Second || (c.MaxElapsed.Duration > 0 && c.Type != CheckHTTP) {
			add(p+".maxElapsed", "HTTP elapsed bound must be positive and at most30s")
		}
		switch c.Type {
		case CheckHTTP:
			assertions := 0
			if c.Body != "" {
				assertions++
			}
			if c.JSONEquals != "" {
				assertions++
				if !jsonoracle.IsValid(c.JSONEquals) {
					add(p+".jsonEquals", "must be bounded strict JSON")
				}
			}
			if c.JSONRecords != nil {
				assertions++
				r := c.JSONRecords
				if e := jsonoracle.Records(r.Expected, r.Expected, r.Keys, r.AllowAdditional); e != nil {
					add(p+".jsonRecords", "invalid expected records or identities")
				}
			}
			if assertions > 1 {
				add(p, "choose one bodyContains, jsonEquals or jsonRecords assertion")
			}
			if !strings.HasPrefix(c.Path, "/") {
				add(p+".path", "must start with /")
			}
			if c.Status != 0 && (c.Status < 100 || c.Status > 599) {
				add(p+".status", "must be a valid HTTP status")
			}
			if c.Run != "" {
				add(p+".run", "not valid for an http check")
			}
		case CheckCommand:
			if strings.TrimSpace(c.Run) == "" {
				add(p+".run", "is required for a command check")
			}
			if c.Path != "" || c.Body != "" || c.Status != 0 || c.JSONEquals != "" || c.JSONRecords != nil {
				add(p, "path, status and bodyContains are not valid for a command check")
			}
		default:
			add(p+".type", "unknown check type %q", c.Type)
		}
	}
}

func keys[V any](m map[string]V) string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

// LooksSecretKey reports whether an environment variable name looks like it
// holds a credential. It is a name heuristic only.
func LooksSecretKey(k string) bool { return looksSecret(k) }

// MaxWritablePaths bounds app.writable_paths.
const MaxWritablePaths = 8

// ValidWritablePath reports whether p is an acceptable tmpfs mount point: an
// absolute, already-clean path with no option separators, that is not the
// root and not under /proc, /sys or /dev. It is lexical; the container image
// decides what exists there (and a symlink like /var/run -> /run is handled
// by the alias check in validateWritablePaths, not here).
func ValidWritablePath(p string) bool {
	if p == "" || p[0] != '/' || p == "/" || path.Clean(p) != p {
		return false
	}
	if strings.ContainsAny(p, ":, \t\n\r\\\"'") {
		return false
	}
	for _, r := range []string{"/proc", "/sys", "/dev"} {
		if p == r || strings.HasPrefix(p, r+"/") {
			return false
		}
	}
	return true
}

func (s *Scenario) validateWritablePaths(add func(string, string, ...any)) {
	w := s.App.WritablePaths
	if len(w) == 0 {
		return
	}
	if s.App.Image == "" && s.App.Build == nil {
		add("app.writable_paths", "only valid with image or build")
		return
	}
	if len(w) > MaxWritablePaths {
		add("app.writable_paths", "at most %d paths (got %d)", MaxWritablePaths, len(w))
	}
	canon := func(p string) string {
		// /var/run is a symlink to /run in common images: treat as one place.
		if p == "/var/run" || strings.HasPrefix(p, "/var/run/") {
			return "/run" + strings.TrimPrefix(p, "/var/run")
		}
		return p
	}
	for i, p := range w {
		f := fmt.Sprintf("app.writable_paths[%d]", i)
		if !ValidWritablePath(p) {
			add(f, "must be an absolute clean path, not / and not under /proc, /sys or /dev (got %q)", p)
			continue
		}
		for j := 0; j < i; j++ {
			if !ValidWritablePath(w[j]) {
				continue
			}
			a, b := canon(w[j]), canon(p)
			if a == b || strings.HasPrefix(b, a+"/") || strings.HasPrefix(a, b+"/") {
				add(f, "overlaps %q (nested or the same place, including /var/run vs /run)", w[j])
			}
		}
	}
}

var envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
