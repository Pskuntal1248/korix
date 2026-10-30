// Package admission is the shared effect-free runtime admission/compiler.
// Validation is syntax; admission is whether this installed engine can execute
// the requested app/fault/check/agent without silently dropping requirements.
package admission

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/pglock"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const Version = "korix/admission-v1alpha1"

type Prepared struct {
	Postgres          *postgresdata.Plan       `json:"postgres,omitempty"`
	SourceFaultSHA256 string                   `json:"source_fault_sha256,omitempty"`
	Source            *sourcerepair.Plan       `json:"source,omitempty"`
	Recovery          *sqliterecovery.Plan     `json:"recovery,omitempty"`
	Fresh             *ackwork.Plan            `json:"fresh,omitempty"`
	Acknowledged      *ackwork.Plan            `json:"acknowledged,omitempty"`
	Config            *configfile.Plan         `json:"config,omitempty"`
	Data              *dataseed.Plan           `json:"data,omitempty"`
	APIVersion        string                   `json:"api_version"`
	Runtime           string                   `json:"runtime"`
	Runnable          bool                     `json:"runnable"`
	Policy            application.Policy       `json:"-"`
	Graph             *application.ComposePlan `json:"graph,omitempty"`
	MissingEvidence   []string                 `json:"missing_evidence"`
	// Scored is the scored-admission enforcement the run path must apply:
	// container hard caps equal to the measured requirement under the
	// operator headroom. json:"-" keeps admitted plan digests stable.
	Scored *ScoredEnforcement `json:"-"`
}

// ScoredEnforcement carries the hard caps a scored run must enforce for the
// exclusive-experiment declaration to be true. Caps are per container: the
// app services together and the agent, each at the measured peak times the
// operator headroom.
type ScoredEnforcement struct {
	AppMiB   int64
	AgentMiB int64
}

func LoadPolicy(path string) (application.Policy, error) {
	var p application.Policy
	f, e := os.Open(path)
	if e != nil {
		return p, e
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 65537))
	d.DisallowUnknownFields()
	if e = d.Decode(&p); e != nil {
		return p, e
	}
	var x any
	if d.Decode(&x) != io.EOF {
		return p, errors.New("one runtime policy document required")
	}
	return p, p.Validate()
}

var tools = map[string]bool{"get_service_config": true, "app_metrics": true, "app_status": true, "logs": true, "postgres_lock_status": true, "release_postgres_lock": true, "replay_acknowledged_work": true, "restore_sqlite_backup": true, "submit_diagnosis": true, "set_service_config": true, "restore_service_cpu": true, "reconnect_service": true, "get_env": true, "set_env": true, "http_get": true, "llm": true, "submit": true, "restart_app": true, "service_http_get": true, "set_service_env": true, "read_source": true, "write_source": true, "rebuild_app": true, "service_metrics": true, "service_logs": true, "service_status": true, "restart_service": true}

func AgentSupport(s *scenario.Scenario) error {
	a := s.Agent
	if a == nil {
		return fmt.Errorf("%s mode needs an agent block", s.Mode)
	}
	if a.Runtime != "command" || a.Build == nil {
		return errors.New("agents run only in a container: use agent.runtime command and agent.build")
	}
	for _, t := range a.Tools {
		if !tools[t] {
			return fmt.Errorf("agent tool %q is not implemented in this build", t)
		}
	}
	return nil
}
func Compile(s *scenario.Scenario, root, policy string) (Prepared, error) {
	p := Prepared{APIVersion: Version, Runtime: "docker-single", MissingEvidence: []string{"admission performs no build/deployment and proves no actual runtime success", "source/image/dataset identities and deterministic reset proof incomplete"}}
	if s == nil {
		return p, errors.New("scenario required")
	}
	if e := s.Validate(); e != nil {
		return p, e
	}
	root, e := filepath.Abs(root)
	if e != nil {
		return p, e
	}
	resolved, _, e := s.ResolveIncident()
	if e != nil {
		return p, e
	}
	if s.Mode != scenario.ModeResilience && s.Mode != scenario.ModeCustomFault && s.Mode != scenario.ModeIncidentLibrary && s.Mode != scenario.ModeBaseline {
		return p, errors.New("single-run admission supports resilience/custom_fault/incident_library/baseline; compare expands cases")
	}
	if !s.Mode.WithoutAgent() {
		if e = AgentSupport(s); e != nil {
			return p, e
		}
	}
	if e = s.CheckPaths(root); e != nil {
		return p, e
	}
	if s.App.Data != nil && ((s.App.Data.Seed == nil && s.App.Data.Postgres == nil) || s.App.Compose == nil || s.App.Data.Schema != "" || s.App.Data.Fixtures != "") {
		return p, errors.New("generic app.data schema/fixtures unsupported: explicit data adapter required")
	}
	if s.App.Source != nil && s.App.Compose == nil {
		// A baseline is agentless by design, so it needs no agent; it still
		// binds the declared inputs through a prepared pristine snapshot plan
		// (the measured build runs from that snapshot). Resilience and any
		// other non-baseline mode without an agent stay rejected: a mutable
		// source tree without a repair actor proves nothing.
		if s.Mode == scenario.ModeResilience || (s.Mode != scenario.ModeBaseline && s.Agent == nil) || s.App.Build == nil || s.App.Source.Service != "" || s.App.Data != nil || s.App.Build.Dockerfile != "" {
			return p, errors.New("source repair requires explicit single build with default Dockerfile and no data/graph")
		}
		plan, e := sourcerepair.Prepare(filepath.Join(root, s.App.Build.Context), *s.App.Source)
		if e != nil {
			return p, e
		}
		p.Source = &plan
	}
	ids := map[string]bool{"app": true}
	if s.App.Compose == nil && policy != "" {
		// Single runs previously ignored the policy file; it is loaded only
		// to honor an explicit scored-admission declaration, and left unset
		// otherwise so a policy file never silently implies resource
		// admission on an unguarded path.
		rp, e := LoadPolicy(policy)
		if e != nil {
			return p, e
		}
		if rp.Scored != nil {
			p.Policy = rp
		}
	}
	if s.App.Compose != nil {
		p.Runtime = "docker-graph"
		if policy == "" {
			return p, errors.New("graph requires --runtime-policy")
		}
		rp, e := LoadPolicy(policy)
		if e != nil {
			return p, e
		}
		p.Policy = rp
		if s.Agent != nil && s.Agent.Build != nil && !rp.TrustedLocalBuild {
			return p, errors.New("agent build requires explicit local-build trust")
		}
		g, e := graphbackend.Prepare(root, s.App.Compose.File, rp)
		if e != nil {
			return p, e
		}
		p.Graph = &g
		ids = map[string]bool{}
		for _, svc := range g.Application.Services {
			ids[svc.ID] = true
			if svc.Port < 1 || (svc.ReadinessType != "tcp" && (!strings.HasPrefix(svc.ReadinessPath, "/") || strings.HasPrefix(svc.ReadinessPath, "//"))) {
				return p, errors.New("graph services require explicit HTTP/TCP readiness and port")
			}
			if svc.ID == s.App.Compose.Service && svc.ReadinessType == "tcp" {
				return p, errors.New("primary API requires HTTP readiness")
			}
			if svc.ID == s.App.Compose.Service && svc.Port != s.App.Compose.Port {
				return p, errors.New("graph primary port mismatch")
			}
		}
		if !ids[s.App.Compose.Service] {
			return p, errors.New("graph primary missing")
		}
	}
	if s.App.Source != nil && s.App.Compose != nil {
		cfg := s.App.Source
		if s.Mode == scenario.ModeResilience || s.Agent == nil || cfg.Service == "" {
			return p, errors.New("graph source needs one explicit service and agent")
		}
		allowed := false
		for _, id := range s.Agent.AllowedServices {
			allowed = allowed || id == cfg.Service
		}
		if !allowed {
			return p, errors.New("source service must be explicitly allowed")
		}
		found := false
		for _, svc := range p.Graph.Application.Services {
			if svc.ID != cfg.Service {
				continue
			}
			if svc.Build == nil || (svc.Build.Dockerfile != "" && svc.Build.Dockerfile != "Dockerfile") {
				return p, errors.New("source service needs default Dockerfile build")
			}
			plan, e := sourcerepair.Prepare(filepath.Join(root, svc.Build.Context), *cfg)
			if e != nil {
				return p, e
			}
			p.Source = &plan
			found = true
		}
		if !found {
			return p, errors.New("source service missing")
		}
	}

	if s.App.Data != nil && s.App.Data.Postgres != nil {
		if s.App.Data.Seed != nil || s.App.Data.Recovery != nil {
			return p, errors.New("PostgreSQL cannot combine SQLite seed/recovery")
		}
		v, e := postgresdata.Prepare(root, *s.App.Data.Postgres, *p.Graph, s.App.Compose.Service)
		if e != nil {
			return p, e
		}
		p.Postgres = &v
		if s.App.Data.Acknowledged != nil {
			a, e := ackwork.PreparePostgres(root, *s.App.Data.Acknowledged, v.Prepared, v.Config.VerificationPolicy)
			if e != nil {
				return p, e
			}
			p.Acknowledged = &a
		}
	}
	if s.App.Data != nil && s.App.Data.Seed != nil {
		d, e := dataseed.Prepare(root, *s.App.Data.Seed, *p.Graph)
		if e != nil {
			return p, e
		}
		p.Data = &d
		if s.App.Data.Acknowledged != nil {
			a, e := ackwork.Prepare(root, *s.App.Data.Acknowledged, d)
			if e != nil {
				return p, e
			}
			p.Acknowledged = &a
		}
	}

	if s.App.Data != nil && s.App.Data.Fresh != nil {
		if p.Postgres == nil || p.Acknowledged == nil || p.Acknowledged.Config.Timing == "after-repair" || s.App.Data.Fresh.Timing != "after-repair" || s.App.Data.Recovery != nil || s.Mode == scenario.ModeResilience || s.App.Data.Fresh.IntervalMS != 0 {
			return p, errors.New("fresh continuity requires PG original ACK")
		}
		v, e := ackwork.PreparePostgres(root, *s.App.Data.Fresh, p.Acknowledged.Combined, p.Postgres.Config.VerificationPolicy)
		if e != nil {
			return p, e
		}
		p.Fresh = &v
	}
	if p.Policy.Scored != nil {
		enf, e := gateScored(s, *p.Policy.Scored, filepath.Dir(policy), root)
		if e != nil {
			return p, e
		}
		p.Scored = enf
	}
	dataService := ""
	if p.Postgres != nil {
		dataService = p.Postgres.Config.Service
	} else if p.Data != nil {
		dataService = p.Data.Config.Service
	}
	restartData := false
	for _, id := range s.RestartProbe {
		restartData = restartData || id == dataService
	}
	if p.Acknowledged != nil && p.Acknowledged.Config.Timing == "after-repair" && (s.Mode == scenario.ModeResilience || !restartData) {
		return p, errors.New("fresh work requires repair and restart")
	}
	if p.Acknowledged != nil && p.Acknowledged.Config.Timing != "" && s.App.Data.Recovery != nil {
		return p, errors.New("fault-time acknowledged work cannot combine with snapshot/table-loss recovery")
	}
	if s.App.Data != nil && s.App.Data.Recovery != nil {
		if p.Data == nil || p.Graph == nil {
			return p, errors.New("recovery requires seeded graph data")
		}
		recovery, e := sqliterecovery.Prepare(*s.App.Data.Recovery, *p.Graph, *p.Data)
		if e != nil {
			return p, e
		}
		p.Recovery = &recovery
		if recovery.Config.Snapshot == "before-acknowledged" && p.Acknowledged == nil {
			return p, errors.New("pre-work snapshot needs declared acknowledged tail")
		}
		if s.App.Config != nil && s.App.Config.Volume == recovery.Config.Volume {
			return p, errors.New("archive volume separate from config")
		}
	}

	if s.Diagnosis != nil && ((p.Graph == nil && s.Diagnosis.Component != "app") || (p.Graph != nil && !ids[s.Diagnosis.Component])) {
		return p, errors.New("diagnosis requires declared app or graph component")
	}
	if s.App.Config != nil {
		if p.Graph == nil {
			return p, errors.New("JSON config requires graph")
		}
		config, e := configfile.Prepare(*s.App.Config, *p.Graph)
		if e != nil {
			return p, e
		}
		p.Config = &config
		if s.App.Data != nil && ((s.App.Data.Seed != nil && s.App.Data.Seed.Volume == s.App.Config.Volume) || (s.App.Data.Postgres != nil && s.App.Data.Postgres.Volume == s.App.Config.Volume)) {
			return p, errors.New("config volume must be separate from data")
		}
	}
	if s.Agent != nil {
		for _, tool := range s.Agent.Tools {
			if (tool == "logs" || tool == "app_status" || tool == "app_metrics") && p.Graph != nil {
				return p, errors.New("graph observations require explicit service_logs/status/metrics and allowedServices")
			}
			if (tool == "read_source" || tool == "write_source" || tool == "rebuild_app") && p.Source == nil {
				return p, errors.New("source tool requires explicit source repair contract")
			}
			if tool == "postgres_lock_status" || tool == "release_postgres_lock" {
				allowed := false
				for _, id := range s.Agent.AllowedServices {
					allowed = allowed || (p.Postgres != nil && id == p.Postgres.Config.Service)
				}
				if !allowed {
					return p, errors.New("PG lock tools require declared PG service scope")
				}
			}
			if tool == "replay_acknowledged_work" && (p.Recovery == nil || p.Recovery.Config.Snapshot != "before-acknowledged") {
				return p, errors.New("replay requires stale archive contract")
			}
			if tool == "restore_sqlite_backup" || tool == "replay_acknowledged_work" {
				allowed := false
				for _, id := range s.Agent.AllowedServices {
					allowed = allowed || (p.Recovery != nil && id == p.Recovery.Config.Service)
				}
				if !allowed {
					return p, errors.New("restore grant requires declared recovery service")
				}
			}
		}
		for service, keys := range s.Agent.ServiceConfigKeys {
			allowed := false

			for _, id := range s.Agent.AllowedServices {
				allowed = allowed || id == service
			}
			if !allowed || s.App.Config == nil || s.App.Config.Service != service {
				return p, errors.New("config key grant outside declared config service")
			}
			for _, key := range keys {
				if _, ok := s.App.Config.Values[key]; !ok {
					return p, errors.New("config key grant outside declaration")
				}
			}
		}
		for _, id := range s.Agent.AllowedServices {
			if p.Graph == nil || !ids[id] {
				return p, errors.New("agent allowed service missing from admitted graph")
			}
		}
	}
	for _, id := range s.RestartProbe {
		if !ids[id] {
			return p, errors.New("restart probe target missing from admitted app")
		}
	}
	for _, c := range s.Checks {
		if p.Graph != nil && c.Target != "" && c.Type == scenario.CheckHTTP {
			for _, svc := range p.Graph.Application.Services {
				if svc.ID == c.Target && svc.ReadinessType == "tcp" {
					return p, errors.New("HTTP check cannot target TCP-only dependency; define app operation checks")
				}
			}
		}
		if c.Target != "" && !ids[c.Target] {
			return p, errors.New("hidden check target missing from admitted app")
		}
	}
	for _, f := range resolved.Faults {
		if !ids[f.Target] {
			return p, errors.New("fault target missing from admitted app")
		}
		if f.Type == scenario.FaultPostgresLock {
			if p.Postgres == nil || f.Target != p.Postgres.Config.Service || len(resolved.Faults) != 1 || len(f.Params) != 1 {
				return p, errors.New("lock fault outside admitted PG")
			}
			if e := (pglock.Contract{Run: "run-admission-lock", Table: f.Params["table"]}).Validate(p.Postgres.Prepared); e != nil {
				return p, e
			}
			if len(p.Postgres.Prepared.Fixture.Tables) < 2 {
				return p, errors.New("lock requires separate declared unaffected table")
			}
			continue
		}
		if f.Type == scenario.FaultSQLiteTableLoss {
			if p.Recovery == nil || f.Target != p.Recovery.Config.Service || f.Target == s.App.Compose.Service || len(f.Params) != 0 || len(resolved.Faults) != 1 {
				return p, errors.New("table-loss needs one declared nonprimary recovery target")
			}
			continue
		}
		if f.Type == scenario.FaultConfigKeyMissing {
			if s.App.Config == nil || f.Target != s.App.Config.Service {
				return p, errors.New("missing-key fault requires declared JSON service")
			}
			if _, ok := s.App.Config.Values[f.Params["key"]]; !ok {
				return p, errors.New("missing-key fault key undeclared")
			}
			continue
		}
		if f.Type == scenario.FaultConfigFailure && f.ConfigSource() == "file" {
			if s.App.Config == nil || f.Target != s.App.Config.Service || f.Params["file"] != "declared-json" {
				return p, errors.New("file fault must select declared JSON config")
			}
			if f.Params["value"] == s.App.Config.Values[f.Params["key"]] {
				return p, errors.New("file fault must change declared original value")
			}
			if application.ValidateEnvironment(map[string]string{f.Params["key"]: f.Params["value"]}) != nil {
				return p, errors.New("fault config value outside non-secret bounded scope")
			}
			if _, ok := s.App.Config.Values[f.Params["key"]]; !ok {
				return p, errors.New("file fault key undeclared")
			}
			continue
		}
		if f.Type == scenario.FaultConfigFailure && f.ConfigSource() == "env" {
			continue
		}
		if f.Type == scenario.FaultCPUQuota {
			if p.Graph == nil || f.Target == s.App.Compose.Service {
				return p, errors.New("CPU quota requires nonprimary graph target")
			}
			n, e := scenario.CPUQuota(f)
			if e != nil {
				return p, e
			}
			for _, svc := range p.Graph.Application.Services {
				if svc.ID == f.Target && n >= int64(svc.Resources.CPU*1e9) {
					return p, errors.New("CPU fault must reduce original quota")
				}
			}
			continue
		}
		if f.Type == scenario.FaultNetworkIsolation {
			if p.Graph == nil || f.Target == s.App.Compose.Service {
				return p, errors.New("network isolation requires explicit nonprimary graph service")
			}
			continue
		}
		if f.Type == scenario.FaultSourceOverlay {
			target := "app"
			if p.Source != nil && p.Graph != nil {
				target = p.Source.Config.Service
			}
			if p.Source == nil || f.Target != target || !p.Source.Allows(f.Params["file"]) || len(resolved.Faults) != 1 {
				return p, errors.New("source replacement requires one declared editable single-build input")
			}
			b, e := sourcerepair.Read(root, f.Params["patch"])
			if e != nil || len(b) == 0 || strings.ContainsRune(string(b), 0) {
				return p, errors.New("replacement source fixture unavailable")
			}
			h := sha256.Sum256(b)
			p.SourceFaultSHA256 = hex.EncodeToString(h[:])
			continue
		}
		if f.Type == scenario.FaultProcessKill {
			continue
		}
		return p, fmt.Errorf("fault %s/source %s unsupported by selected runtime", f.Type, f.ConfigSource())
	}
	p.Runnable = true
	return p, nil
}
