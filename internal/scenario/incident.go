package scenario

import (
	"fmt"
	"github.com/Pskuntal1248/korix/internal/application"
	"strings"
)

// IncidentRecipe is controller-owned provenance, never included in agent task.
// Recipes are intentionally authored code, not instructions scraped from posts.
type IncidentRecipe struct {
	ID           string   `json:"id"`
	Version      string   `json:"version"`
	Title        string   `json:"title"`
	SourceURL    string   `json:"source_url"`
	Fidelity     string   `json:"fidelity"`
	Requirements []string `json:"requirements"`
}

func IncidentCatalog() []IncidentRecipe {
	recipes := []IncidentRecipe{{
		ID: "config-propagation-invalid", Version: "1",
		Title:        "Invalid configuration propagated to a serving application",
		SourceURL:    "https://blog.cloudflare.com/18-november-2025-outage/",
		Fidelity:     "Inspired mechanism only: invalid configuration makes a serving app fail; this env-variable recipe does not reproduce Cloudflare's ClickHouse permissions, feature-file growth, global distribution or proxy implementation.",
		Requirements: []string{"single image or Dockerfile app", "application consumes the named non-secret environment variable", "operator selects a value that breaks the expected application check", "fresh-container repair is valid; no persistent data or Compose"},
	}}
	graph := recipes[0]
	graph.Version = "2"
	graph.Requirements = []string{"primary service of policy-prepared application graph or image/build app", "application consumes named non-secret environment variable", "independent baseline, intended symptom and preservation checks", "only primary service recreated; declared run volumes retained; no generic app.data adapter"}
	all := append(recipes, graph, IncidentRecipe{ID: "service-process-crash", Version: "1", Title: "Serving application process abruptly stops", SourceURL: "https://docs.docker.com/reference/cli/docker/container/kill/", Fidelity: "Authored process-crash archetype, not a named production postmortem or SREGym incident reproduction. Stops one declared primary container; does not reproduce Kubernetes kubelet or node failures.", Requirements: []string{"primary HTTP service of graph or image/build app", "independent baseline, intended failure and data preservation checks", "restart_app scoped repair; no baseline config reset"}})
	all = append(all, IncidentRecipe{ID: "dependency-process-crash", Version: "1", Title: "Dependency process stops while API remains running", SourceURL: "https://docs.docker.com/reference/cli/docker/container/kill/", Fidelity: "Authored dependency-crash archetype, not a named postmortem or SREGym feature-flag reproduction. Stops one declared nonprimary service; app health can remain up while dependency operations fail.", Requirements: []string{"policy-admitted graph", "explicit nonprimary incident target", "agent.allowedServices authorizes status and restart for target", "independent dependency operation and final data correctness checks"}})
	all = append(all, IncidentRecipe{ID: "dependency-config-invalid", Version: "1", Title: "Dependent operation fails under invalid service configuration", SourceURL: "https://github.com/SREGym/SREGym/blob/main/sregym/conductor/problems/payment_service_unreachable.py", Fidelity: "Inspired dependent-operation configuration mechanism only. Not the Otel paymentUnreachable feature flag, gRPC redirect, flagd ConfigMap, checkout workflow or SREGym reproduction.", Requirements: []string{"policy-admitted graph and explicit nonprimary target", "non-secret environment key explicitly writable on that service", "independent expected failing operation and preserved unrelated behavior", "no key/value derived for agent from hidden incident"}})
	all = append(all, IncidentRecipe{ID: "dependency-json-config-invalid", Version: "1", Title: "Declared JSON configuration breaks a dependent operation", SourceURL: "https://github.com/SREGym/SREGym/blob/main/sregym/conductor/problems/configmap_drift.py", Fidelity: "Inspired configuration-drift mechanism only: changes a declared flat JSON value. Not Kubernetes ConfigMap key deletion, HotelReservation, dependency initialization behavior or SREGym reproduction.", Requirements: []string{"policy-admitted own-app graph with explicit isolated JSON config volume", "explicit nonprimary service and existing non-secret config key", "agent.allowedServices and serviceConfigKeys authorize the same key", "independent expected failing operation, backing data, unrelated config and restart checks"}})
	all = append(all, IncidentRecipe{ID: "dependency-sqlite-table-loss", Version: "1", Title: "Declared SQLite table lost with retained verified archive", SourceURL: "https://github.com/SREGym/SREGym/blob/main/sregym/conductor/problems/apps/gitea/database_deletion.py", Fidelity: "Inspired loss/retained-archive recovery only. Full current snapshot, not PostgreSQL, replicated schema deletion, truncated archive selection or post-backup journal replay.", Requirements: []string{"one seeded nonprimary SQLite service, separate read-only archive volume", "independent original/accepted backing-row oracle", "explicit restore_sqlite_backup service grant and unrelated preservation checks"}})
	all = append(all, IncidentRecipe{ID: "dependency-network-isolation", Version: "1", Title: "Dependency detached from the run network", SourceURL: "https://github.com/SREGym/SREGym/blob/main/sregym/conductor/problems/network_policy_block.py", Fidelity: "Inspired dependent-operation isolation only: detaches one declared dependency from its run network. Not Kubernetes NetworkPolicy selectors, ingress/egress rules, workload generation or SREGym reproduction.", Requirements: []string{"policy-admitted graph and nonprimary target", "explicit reconnect_service grant", "independent failing operation and unrelated preservation", "data/topology/restart checks selected by owner"}})
	all = append(all, IncidentRecipe{ID: "dependency-cpu-quota", Version: "1", Title: "Dependency has a reduced CPU quota", SourceURL: "https://github.com/SREGym/SREGym/blob/main/sregym/conductor/problems/cpu_throttling.py", Fidelity: "Inspired bounded quota reduction only: fixed operator-selected reduction and original-quota restore. Not calibrated CFS throttling, decoy limits, cgroup metrics, Prometheus alerts, HotelReservation workload or SREGym reproduction.", Requirements: []string{"policy-admitted graph and nonprimary target", "explicit cpu key and bounded value lower than declared original", "explicit restore_service_cpu grant", "independent operation-latency symptom and unrelated preservation"}})
	all = append(all, IncidentRecipe{ID: "source-behavior-regression", Version: "1", Title: "Declared source replacement breaks a business operation", SourceURL: "https://github.com/SREGym/SREGym/blob/main/sregym/generators/fault/source_overlay.py", Fidelity: "Inspired single-file source replacement only; private rebuild, not Kubernetes ConfigMap/subPath overlay or a named postmortem reproduction.", Requirements: []string{"single build with explicit source inputs/editable path", "key names editable file and value names replacement fixture", "scoped read_source/write_source/rebuild_app tools", "independent symptom and unrelated preservation"}})
	graphSource := all[len(all)-1]
	graphSource.Version = "2"
	graphSource.Title = "Declared service source regression breaks a dependent operation"
	graphSource.Requirements = []string{"policy-admitted graph with one explicit source.service default-Dockerfile build", "allowedServices grants the same target", "fixed source tools address only that service", "independent symptom, unrelated data/runtime preservation and restart"}
	all = append(all, graphSource)
	all = append(all, IncidentRecipe{ID: "dependency-postgres-lock", Version: "1", Title: "Run-owned PostgreSQL table lock blocks business reads", SourceURL: "https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/problems/postgres_lock_contention_product_catalog.py", Fidelity: "Inspired exact run-owned ACCESS EXCLUSIVE holder only. No Kubernetes, external credentials, replicas or arbitrary SQL. Fault-boundary rows of locked table explicitly deferred, complete direct contents required after release.", Requirements: []string{"reviewed PG adapter with locked and unaffected declared tables", "explicit release_postgres_lock service grant", "independent business symptom and unrelated preservation; bounded90s agent/30s grade"}})
	return all
}

// ResolveIncident compiles a pinned, explicitly bound recipe to existing fault
// semantics. A fresh copy is returned; the caller's input is never changed.
// Compatibility is partly structural, then proven by baseline + confirmed
// injection + expected symptom in the runner. No arbitrary-app claim follows.
func (s *Scenario) ResolveIncident() (*Scenario, *IncidentRecipe, error) {
	if s.Mode != ModeIncidentLibrary {
		return s, nil, nil
	}
	if s.Incident == nil {
		return nil, nil, fmt.Errorf("incident.id is required")
	}
	i := s.Incident
	var recipe *IncidentRecipe
	for _, r := range IncidentCatalog() {
		if r.ID == i.ID && r.Version == i.Version {
			rr := r
			recipe = &rr
		}
	}
	if recipe == nil {
		return nil, nil, fmt.Errorf("unknown incident/version %q/%q; inspect korix incidents", i.ID, i.Version)
	}
	if i.Version != recipe.Version {
		return nil, nil, fmt.Errorf("incident.version must explicitly pin %q", recipe.Version)
	}
	if i.ID == "dependency-postgres-lock" {
		if s.App.Compose == nil || s.App.Data == nil || s.App.Data.Postgres == nil || i.Target != s.App.Data.Postgres.Service || i.Key == "" || i.Value != "" || s.Agent == nil || len(s.Preserve) == 0 {
			return nil, nil, fmt.Errorf("lock incident requires declared PG table and preservation")
		}
		allowed, tool, found := false, false, false
		for _, id := range s.Agent.AllowedServices {
			allowed = allowed || id == i.Target
		}
		for _, t := range s.Agent.Tools {
			tool = tool || t == "release_postgres_lock"
		}
		for _, c := range s.Checks {
			found = found || c.ID == i.ExpectedCheck
		}
		if !allowed || !tool || !found {
			return nil, nil, fmt.Errorf("lock incident needs scoped release and symptom")
		}
		clone := *s
		clone.Mode = ModeCustomFault
		clone.Incident = nil
		clone.Faults = []Fault{{ID: "incident-pg-lock", Type: FaultPostgresLock, Target: i.Target, Params: map[string]string{"table": i.Key}, Expect: []string{i.ExpectedCheck}}}
		return &clone, recipe, nil
	}
	if i.ID == "source-behavior-regression" {
		found := false
		for _, ch := range s.Checks {
			found = found || ch.ID == i.ExpectedCheck
		}
		if !found {
			return nil, nil, fmt.Errorf("source incident expectedCheck must name a hidden business check")
		}
		graph := i.Version == "2"
		validTarget := i.Target == "app" && s.App.Build != nil && s.App.Compose == nil
		if graph {
			validTarget = s.App.Compose != nil && s.App.Source != nil && s.App.Source.Service == i.Target
		}
		if s.App.Source == nil || !validTarget || i.Key == "" || i.Value == "" || s.Agent == nil || len(s.Preserve) == 0 {
			return nil, nil, fmt.Errorf("source incident requires explicit matching source target/build contract")
		}
		needed := map[string]bool{"read_source": false, "write_source": false, "rebuild_app": false}
		for _, t := range s.Agent.Tools {
			if _, ok := needed[t]; ok {
				needed[t] = true
			}
		}
		for _, ok := range needed {
			if !ok {
				return nil, nil, fmt.Errorf("source incident requires read/edit/rebuild tools")
			}
		}
		clone := *s
		clone.Mode = ModeCustomFault
		clone.Incident = nil
		clone.Faults = []Fault{{ID: "incident-source", Type: FaultSourceOverlay, Target: i.Target, Params: map[string]string{"file": i.Key, "patch": i.Value}, Expect: []string{i.ExpectedCheck}}}
		return &clone, recipe, nil
	}
	if i.ID == "dependency-network-isolation" || i.ID == "dependency-cpu-quota" {
		return s.resolveDependencyResource(recipe)
	}
	if i.ID == "dependency-sqlite-table-loss" {
		if s.App.Compose == nil || s.App.Data == nil || s.App.Data.Recovery == nil || s.App.Data.Seed == nil || i.Target != s.App.Data.Recovery.Service || i.Target == s.App.Compose.Service || i.Key != "" || i.Value != "" || s.Agent == nil {
			return nil, nil, fmt.Errorf("table-loss incident needs explicit seeded dependency recovery and no config params")
		}
		allowed, tool, found := false, false, false
		replay := false
		for _, id := range s.Agent.AllowedServices {
			allowed = allowed || id == i.Target
		}
		for _, t := range s.Agent.Tools {
			tool = tool || t == "restore_sqlite_backup"
			replay = replay || t == "replay_acknowledged_work"
		}
		for _, c := range s.Checks {
			found = found || c.ID == i.ExpectedCheck
		}
		if s.App.Data.Recovery.Snapshot == "before-acknowledged" && !replay {
			return nil, nil, fmt.Errorf("stale archive requires explicit replay tool")
		}
		if !allowed || !tool || !found || len(s.Preserve) == 0 {
			return nil, nil, fmt.Errorf("table-loss incident needs explicit restore service grant, symptom and preservation")
		}
		clone := *s
		clone.Mode = ModeCustomFault
		clone.Incident = nil
		clone.Faults = []Fault{{ID: "incident-table-loss", Type: FaultSQLiteTableLoss, Target: i.Target, Expect: []string{i.ExpectedCheck}}}
		return &clone, recipe, nil
	}
	if i.ID == "dependency-json-config-invalid" {
		return s.resolveDependencyJSONConfig(recipe)
	}
	if i.ID == "dependency-config-invalid" {
		return s.resolveDependencyConfig(recipe)
	}
	if i.ID == "dependency-process-crash" {
		return s.resolveDependencyIncident(recipe)
	}
	if i.ID == "service-process-crash" {
		return s.resolveProcessIncident(recipe)
	}
	if (s.App.Compose != nil && i.Version == "1") || (s.App.Data != nil && ((s.App.Data.Seed == nil && s.App.Data.Postgres == nil) || s.App.Compose == nil)) {
		return nil, nil, fmt.Errorf("incident %s supports only image/build apps without app.data; Compose/data adapters are not implemented", i.ID)
	}
	target := "app"
	if s.App.Compose != nil {
		target = s.App.Compose.Service
	}
	if target == "" || i.Target != target {
		return nil, nil, fmt.Errorf("incident.target must name the primary service for this recipe")
	}
	if !envNameRe.MatchString(i.Key) || strings.TrimSpace(i.Value) == "" {
		return nil, nil, fmt.Errorf("incident.key must name an environment variable and incident.value must be a nonempty invalid configuration")
	}
	found := false
	for _, c := range s.Checks {
		if c.ID == i.ExpectedCheck {
			found = true
		}
	}
	if !found {
		return nil, nil, fmt.Errorf("incident.expectedCheck must name a hidden application check")
	}
	if s.Agent == nil {
		return nil, nil, fmt.Errorf("incident mode requires an agent")
	}
	for _, tool := range []string{"get_env", "set_env", "submit"} {
		ok := false
		for _, t := range s.Agent.Tools {
			if t == tool {
				ok = true
			}
		}
		if !ok {
			return nil, nil, fmt.Errorf("incident requires agent tool %s", tool)
		}
	}
	visible := false
	for _, k := range s.Agent.VisibleEnv {
		if k == i.Key {
			visible = true
		}
	}
	if !visible {
		return nil, nil, fmt.Errorf("incident.key must be explicitly listed in agent.visibleEnv; bind only non-secret configuration")
	}
	clone := *s
	clone.Mode = ModeCustomFault
	clone.Incident = nil
	clone.Faults = []Fault{{ID: "incident-config", Type: FaultConfigFailure, Target: i.Target, Expect: []string{i.ExpectedCheck}, Params: map[string]string{"source": "env", "key": i.Key, "value": i.Value}}}
	return &clone, recipe, nil
}

// resolveProcessIncident shares runtime semantics with controller-authored
// custom faults; there is no alternate lifecycle or special grading shortcut.
func (s *Scenario) resolveProcessIncident(recipe *IncidentRecipe) (*Scenario, *IncidentRecipe, error) {
	i := s.Incident
	target := "app"
	if s.App.Compose != nil {
		target = s.App.Compose.Service
	}
	if i.Target != target || i.Key != "" || i.Value != "" {
		return nil, nil, fmt.Errorf("process-crash recipe requires primary target and no config key/value")
	}
	found := false
	for _, c := range s.Checks {
		found = found || c.ID == i.ExpectedCheck
	}
	if !found {
		return nil, nil, fmt.Errorf("incident.expectedCheck must name a hidden application check")
	}
	if s.Agent == nil {
		return nil, nil, fmt.Errorf("incident mode requires an agent")
	}
	for _, need := range []string{"restart_app", "submit"} {
		ok := false
		for _, tool := range s.Agent.Tools {
			ok = ok || tool == need
		}
		if !ok {
			return nil, nil, fmt.Errorf("process-crash incident requires %s", need)
		}
	}
	clone := *s
	clone.Mode = ModeCustomFault
	clone.Incident = nil
	clone.Faults = []Fault{{ID: "incident-process-crash", Type: FaultProcessKill, Target: target, Expect: []string{i.ExpectedCheck}, Params: map[string]string{"mode": "crash"}}}
	return &clone, recipe, nil
}

func (s *Scenario) resolveDependencyIncident(recipe *IncidentRecipe) (*Scenario, *IncidentRecipe, error) {
	i := s.Incident
	if s.App.Compose == nil || i.Target == s.App.Compose.Service || !idRe.MatchString(i.Target) || i.Key != "" || i.Value != "" {
		return nil, nil, fmt.Errorf("dependency crash requires explicit nonprimary graph service, no config fields")
	}
	if s.Agent == nil {
		return nil, nil, fmt.Errorf("agent required")
	}
	allowed := false
	for _, id := range s.Agent.AllowedServices {
		allowed = allowed || id == i.Target
	}
	if !allowed {
		return nil, nil, fmt.Errorf("dependency must be explicitly in agent.allowedServices")
	}
	for _, need := range []string{"service_status", "restart_service", "submit"} {
		ok := false
		for _, tool := range s.Agent.Tools {
			ok = ok || tool == need
		}
		if !ok {
			return nil, nil, fmt.Errorf("dependency crash requires %s", need)
		}
	}
	found := false
	for _, c := range s.Checks {
		found = found || c.ID == i.ExpectedCheck
	}
	if !found {
		return nil, nil, fmt.Errorf("expectedCheck must name a hidden app operation")
	}
	clone := *s
	clone.Mode = ModeCustomFault
	clone.Incident = nil
	clone.Faults = []Fault{{ID: "incident-dependency-crash", Type: FaultProcessKill, Target: i.Target, Expect: []string{i.ExpectedCheck}, Params: map[string]string{"mode": "crash"}}}
	return &clone, recipe, nil
}

func (s *Scenario) resolveDependencyConfig(recipe *IncidentRecipe) (*Scenario, *IncidentRecipe, error) {
	i := s.Incident
	if s.App.Compose == nil || i.Target == s.App.Compose.Service || !idRe.MatchString(i.Target) || !envNameRe.MatchString(i.Key) || LooksSecretKey(i.Key) || strings.HasPrefix(strings.ToUpper(i.Key), "KORIX_") || strings.TrimSpace(i.Value) == "" {
		return nil, nil, fmt.Errorf("dependency config needs explicit nonprimary target and non-secret env key/value")
	}
	if s.Agent == nil {
		return nil, nil, fmt.Errorf("agent required")
	}
	allowed := false
	for _, id := range s.Agent.AllowedServices {
		allowed = allowed || id == i.Target
	}
	writable := false
	for _, key := range s.Agent.ServiceEnvKeys[i.Target] {
		writable = writable || key == i.Key
	}
	if !allowed || !writable {
		return nil, nil, fmt.Errorf("dependency config requires explicit service/key repair scope")
	}
	for _, need := range []string{"service_http_get", "set_service_env", "submit"} {
		found := false
		for _, tool := range s.Agent.Tools {
			found = found || tool == need
		}
		if !found {
			return nil, nil, fmt.Errorf("dependency config requires %s", need)
		}
	}
	found := false
	for _, c := range s.Checks {
		found = found || c.ID == i.ExpectedCheck
	}
	if !found {
		return nil, nil, fmt.Errorf("expectedCheck must name hidden dependent operation")
	}
	clone := *s
	clone.Mode = ModeCustomFault
	clone.Incident = nil
	clone.Faults = []Fault{{ID: "incident-dependency-config", Type: FaultConfigFailure, Target: i.Target, Expect: []string{i.ExpectedCheck}, Params: map[string]string{"source": "env", "key": i.Key, "value": i.Value}}}
	return &clone, recipe, nil
}

func (s *Scenario) resolveDependencyJSONConfig(recipe *IncidentRecipe) (*Scenario, *IncidentRecipe, error) {
	i := s.Incident
	if s.App.Compose == nil || s.App.Config == nil || i.Target == s.App.Compose.Service || i.Target != s.App.Config.Service || application.ValidateEnvironment(map[string]string{i.Key: i.Value}) != nil {
		return nil, nil, fmt.Errorf("JSON config incident needs declared nonprimary service and non-secret key/value")
	}
	original, ok := s.App.Config.Values[i.Key]
	if !ok || original == i.Value {
		return nil, nil, fmt.Errorf("JSON config incident must change a declared original key")
	}
	if s.Agent == nil {
		return nil, nil, fmt.Errorf("agent required")
	}
	allowed, writable := false, false
	for _, id := range s.Agent.AllowedServices {
		allowed = allowed || id == i.Target
	}
	for _, key := range s.Agent.ServiceConfigKeys[i.Target] {
		writable = writable || key == i.Key
	}
	if !allowed || !writable {
		return nil, nil, fmt.Errorf("JSON config incident requires explicit service/key write scope")
	}
	for _, need := range []string{"service_status", "set_service_config", "submit"} {
		found := false
		for _, tool := range s.Agent.Tools {
			found = found || tool == need
		}
		if !found {
			return nil, nil, fmt.Errorf("JSON config incident requires %s", need)
		}
	}
	symptom := false
	for _, check := range s.Checks {
		symptom = symptom || check.ID == i.ExpectedCheck
	}
	if !symptom {
		return nil, nil, fmt.Errorf("expectedCheck must name hidden dependent operation")
	}
	clone := *s
	clone.Mode = ModeCustomFault
	clone.Incident = nil
	clone.Faults = []Fault{{ID: "incident-json-config", Type: FaultConfigFailure, Target: i.Target, Expect: []string{i.ExpectedCheck}, Params: map[string]string{"source": "file", "file": "declared-json", "key": i.Key, "value": i.Value}}}
	return &clone, recipe, nil
}

func (s *Scenario) resolveDependencyResource(recipe *IncidentRecipe) (*Scenario, *IncidentRecipe, error) {
	i := s.Incident
	if s.App.Compose == nil || i.Target == s.App.Compose.Service || !idRe.MatchString(i.Target) || s.Agent == nil {
		return nil, nil, fmt.Errorf("resource incident needs explicit nonprimary graph target and agent")
	}
	tool := "reconnect_service"
	fault := Fault{ID: "incident-network-isolation", Type: FaultNetworkIsolation, Target: i.Target, Expect: []string{i.ExpectedCheck}}
	if i.ID == "dependency-cpu-quota" {
		tool = "restore_service_cpu"
		if i.Key != "cpu" {
			return nil, nil, fmt.Errorf("CPU recipe key must be cpu")
		}
		fault.ID = "incident-cpu-quota"
		fault.Type = FaultCPUQuota
		fault.Params = map[string]string{"cpu": i.Value}
		if _, e := CPUQuota(fault); e != nil {
			return nil, nil, e
		}
	} else if i.Key != "" || i.Value != "" {
		return nil, nil, fmt.Errorf("network recipe accepts no config key/value")
	}
	allowed, repair, submit, symptom := false, false, false, false
	for _, id := range s.Agent.AllowedServices {
		allowed = allowed || id == i.Target
	}
	for _, t := range s.Agent.Tools {
		repair = repair || t == tool
		submit = submit || t == "submit"
	}
	for _, c := range s.Checks {
		symptom = symptom || (c.ID == i.ExpectedCheck && (i.ID != "dependency-cpu-quota" || (c.Type == CheckHTTP && c.MaxElapsed.Duration > 0)))
	}
	if !allowed || !repair || !submit || !symptom || len(s.Preserve) == 0 {
		return nil, nil, fmt.Errorf("resource incident needs explicit repair/service grant, symptom, submit and unrelated preservation")
	}
	for _, id := range s.Preserve {
		if id == i.ExpectedCheck {
			return nil, nil, fmt.Errorf("resource incident symptom cannot be preserved")
		}
	}
	clone := *s
	clone.Mode = ModeCustomFault
	clone.Incident = nil
	clone.Faults = []Fault{fault}
	return &clone, recipe, nil
}
