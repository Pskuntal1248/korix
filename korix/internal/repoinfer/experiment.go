package repoinfer

import (
	"errors"
	"fmt"
	"time"

	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// ExperimentAnswers are the operator's explicit confirmations selecting
// among derived candidates. Every field must match derived evidence or the
// emission refuses: confirmed candidates replace blank operator-authored
// fields, they never bypass the evidence.
type ExperimentAnswers struct {
	Context       string
	Name          string
	Port          int
	ReadinessPath string
	Editable      []string
	// BusinessPath is the confirmed business check route; must equal a
	// derived check candidate.
	BusinessPath string
	// WritablePaths carries the reviewed profile's declared writable paths so
	// emit does not silently drop them.
	WritablePaths []string
	// BusinessCheckID names the hidden business check the incident expects
	// to fail (default "business").
	BusinessCheckID string
	// BusinessCommand is an operator-authored independent oracle command.
	// When set, the business check runs this command instead of an HTTP
	// GET: the authored oracle, never derived, binds the expected symptom.
	BusinessCommand string
	// PreservePaths are the confirmed unrelated preservation check routes;
	// each must equal a different derived check candidate.
	PreservePaths []string
	// PreserveCheckIDs optionally names the preserve checks (default
	// preserve-1..N); when set it must pair 1:1 with PreservePaths.
	PreserveCheckIDs []string
	// PreserveBodies optionally sets a body-contains expectation per
	// preservation route (pairing 1:1); a non-empty entry makes that check
	// a body check with the default status instead of a 200-status check.
	PreserveBodies []string
	// IncidentID selects the incident recipe; it must map from a derived
	// fault candidate (recipeFaultCompat) so the pairing stays
	// evidence-bound.
	IncidentID string
	// IncidentKey/Value carry recipe parameters where the recipe requires
	// them (config recipes, source-regression recipes); they must be empty
	// otherwise. For source-behavior-regression the key must be a
	// confirmed editable input and the value the operator-authored
	// replacement fixture (an authored fault payload, never app source).
	IncidentKey   string
	IncidentValue string
	// AgentRuntime, Entrypoint and AgentBuild are operator decisions about
	// the agent under test; they are never derived from the app stack.
	// AgentBuild is the agent build context (the supported container-agent
	// template); required for runtime "command".
	AgentRuntime string
	Entrypoint   string
	AgentBuild   string
	// AgentTask is the operator-authored symptom statement; empty uses the
	// engine default task.
	AgentTask string
	// AgentMaxSteps optionally bounds agent steps (0 = engine default).
	AgentMaxSteps int
	// LimitSetup/LimitAgent/LimitManifest/LimitGrade/LimitTeardown are
	// optional phase budget overrides as Go duration strings; empty keeps
	// the conservative defaults below.
	LimitSetup    string
	LimitAgent    string
	LimitManifest string
	LimitGrade    string
	LimitTeardown string
}

// recipeFaultCompat maps single-app-compatible incident recipes to the
// static fault trait whose discovery makes the recipe a candidate. Graph
// and dependency recipes are deliberately absent: they require a prepared
// graph, which a single build app cannot satisfy, so they refuse here.
var recipeFaultCompat = map[string]string{
	"service-process-crash":      "process_kill",
	"config-propagation-invalid": "config_failure",
	"source-behavior-regression": "source_overlay",
}

// ExperimentProfile translates a confirmed proposal plus confirmed
// candidates into a full onboarding profile: app setup from the proposal
// and experiment sections bound to derived evidence. Fail-closed: any
// answer that does not match a derived candidate refuses. The emitted
// profile still cannot run without the scored measured-profile admission
// gate; this emission executes nothing.
func (p Proposal) ExperimentProfile(c Candidates, a ExperimentAnswers) (onboarding.Profile, error) {
	var prof onboarding.Profile
	prof, err := p.OnboardingProfile(OnboardingAnswers{
		Context: a.Context, Name: a.Name, Port: a.Port,
		ReadinessPath: a.ReadinessPath, Editable: a.Editable,
		WritablePaths: a.WritablePaths,
	})
	if err != nil {
		return prof, err
	}
	checkRoute := func(path, role string) error {
		for _, ch := range c.Checks {
			if ch.Route == path {
				return nil
			}
		}
		return fmt.Errorf("%s %q is not a derived check candidate; run korix infer --emit-candidates and confirm one of the listed routes", role, path)
	}
	if err := checkRoute(a.BusinessPath, "business path"); err != nil {
		return prof, err
	}
	if len(a.PreservePaths) == 0 {
		return prof, errors.New("at least one preservation route is required so an unrelated check proves the fault is scoped")
	}
	seenPreserve := map[string]bool{}
	for _, path := range a.PreservePaths {
		if err := checkRoute(path, "preservation path"); err != nil {
			return prof, err
		}
		if path == a.BusinessPath || seenPreserve[path] {
			return prof, errors.New("preservation checks must be unrelated to the business check and distinct: choose different derived routes")
		}
		seenPreserve[path] = true
	}
	if len(a.PreserveCheckIDs) > 0 && len(a.PreserveCheckIDs) != len(a.PreservePaths) {
		return prof, errors.New("preserve check IDs must pair 1:1 with preservation routes")
	}
	if len(a.PreserveBodies) > 0 && len(a.PreserveBodies) != len(a.PreservePaths) {
		return prof, errors.New("preserve body expectations must pair 1:1 with preservation routes")
	}
	needTrait, ok := recipeFaultCompat[a.IncidentID]
	if !ok {
		return prof, fmt.Errorf("incident %q is not single-app candidate-compatible (supported from derived traits: service-process-crash, config-propagation-invalid, source-behavior-regression)", a.IncidentID)
	}
	found := false
	for _, f := range c.Faults {
		if f.Fault == needTrait {
			found = true
		}
	}
	if !found {
		return prof, fmt.Errorf("incident %q needs discovered trait %q, which this repository's evidence does not show; not candidate-compatible", a.IncidentID, needTrait)
	}
	version := ""
	for _, r := range scenario.IncidentCatalog() {
		if r.ID == a.IncidentID && r.Version == "1" {
			version = r.Version
		}
	}
	if version == "" {
		return prof, fmt.Errorf("incident %q has no single-app recipe version in the catalog", a.IncidentID)
	}
	switch a.IncidentID {
	case "service-process-crash":
		if a.IncidentKey != "" || a.IncidentValue != "" {
			return prof, errors.New("process-crash recipe takes no key/value; target is the primary app")
		}
	case "config-propagation-invalid":
		if a.IncidentKey == "" || a.IncidentValue == "" {
			return prof, errors.New("config-propagation recipe requires the operator-selected non-secret env key and breaking value")
		}
	case "source-behavior-regression":
		if a.IncidentKey == "" || a.IncidentValue == "" {
			return prof, errors.New("source-regression recipe requires the operator-confirmed editable file (key) and authored replacement fixture (value)")
		}
		editable := false
		for _, f := range a.Editable {
			if f == a.IncidentKey {
				editable = true
			}
		}
		if !editable {
			return prof, fmt.Errorf("source-regression key %q must be a confirmed editable source input", a.IncidentKey)
		}
		for _, f := range p.Files {
			if f == a.IncidentValue {
				return prof, fmt.Errorf("source-regression value %q is an app source input; the replacement fixture must be an authored payload outside the app build", a.IncidentValue)
			}
		}
	}
	if a.AgentRuntime != "python" && a.AgentRuntime != "command" {
		return prof, errors.New("agent runtime must be python or command (the agent under test; never derived from the app stack)")
	}
	if a.Entrypoint == "" {
		return prof, errors.New("agent entrypoint is an operator decision and cannot be inferred from the repository")
	}
	if a.AgentRuntime == "command" && a.AgentBuild == "" {
		return prof, errors.New("container agents (runtime command) require the agent build context, for example the supported agent template directory")
	}
	businessID := a.BusinessCheckID
	if businessID == "" {
		businessID = "business"
	}
	prof.Incident = scenario.Incident{
		ID:            a.IncidentID,
		Version:       version,
		Target:        "app",
		Key:           a.IncidentKey,
		Value:         a.IncidentValue,
		ExpectedCheck: businessID,
	}
	if a.BusinessCommand != "" {
		prof.Checks = append(prof.Checks, scenario.Check{ID: businessID, Type: scenario.CheckCommand, Run: a.BusinessCommand})
	} else {
		prof.Checks = append(prof.Checks, scenario.Check{ID: businessID, Type: scenario.CheckHTTP, Path: a.BusinessPath, Status: 200})
	}
	for i, path := range a.PreservePaths {
		id := fmt.Sprintf("preserve-%d", i+1)
		if len(a.PreserveCheckIDs) > 0 {
			id = a.PreserveCheckIDs[i]
		}
		ch := scenario.Check{ID: id, Type: scenario.CheckHTTP, Path: path, Status: 200}
		if len(a.PreserveBodies) > 0 && a.PreserveBodies[i] != "" {
			ch.Status = 0
			ch.Body = a.PreserveBodies[i]
		}
		prof.Checks = append(prof.Checks, ch)
		prof.Preserve = append(prof.Preserve, id)
	}
	// The emitted profile declares its measured load window explicitly so a
	// bootstrap measurement can bind the exact app setup, source inputs and
	// workload the scored gate will later demand. Command-oracle business
	// checks grade; they are not per-second traffic probes, so the window
	// spans the declared HTTP checks (business route when it is HTTP, plus
	// every preservation route).
	var loadChecks []string
	if a.BusinessCommand == "" {
		loadChecks = append(loadChecks, businessID)
	}
	loadChecks = append(loadChecks, prof.Preserve...)
	prof.Workload = &scenario.Workload{
		DuringRepair:     true,
		MaxDuringSamples: 120,
		Checks:           loadChecks,
		Samples:          2,
		Interval:         scenario.Duration{Duration: time.Second},
	}
	tools := []string{"restart_app", "submit", "http_get"}
	if a.IncidentID == "source-behavior-regression" {
		// Source repair needs the scoped source tools; the catalog recipe
		// requires exactly these.
		tools = []string{"read_source", "write_source", "rebuild_app", "http_get", "submit"}
	}
	prof.Agent = &scenario.Agent{
		Runtime:    a.AgentRuntime,
		Entrypoint: a.Entrypoint,
		Tools:      tools,
	}
	if a.AgentTask != "" {
		prof.Agent.Task = a.AgentTask
	}
	if a.AgentMaxSteps < 0 {
		return prof, errors.New("agent max steps cannot be negative")
	}
	prof.Agent.MaxSteps = a.AgentMaxSteps
	if a.AgentBuild != "" {
		prof.Agent.Build = &scenario.AgentBuild{Context: a.AgentBuild}
	}
	limits := map[*scenario.Duration]struct{ def, override string }{
		&prof.Limits.Setup:    {"2m", a.LimitSetup},
		&prof.Limits.Agent:    {"2m", a.LimitAgent},
		&prof.Limits.Manifest: {"30s", a.LimitManifest},
		&prof.Limits.Grade:    {"1m", a.LimitGrade},
		&prof.Limits.Teardown: {"1m", a.LimitTeardown},
	}
	for dst, l := range limits {
		d := l.def
		if l.override != "" {
			d = l.override
		}
		parsed, err := time.ParseDuration(d)
		if err != nil || parsed <= 0 {
			return prof, fmt.Errorf("invalid phase budget %q", d)
		}
		dst.Duration = parsed
	}
	return prof, nil
}

// AnswersFromProfile maps a reviewed onboarding profile's authored
// experiment fields back into ExperimentAnswers so the combined
// emit-and-measure path needs no hand-copied oracle strings: the authored
// values come from the reviewed profile artifact, and ExperimentProfile
// still refuses any answer the derived evidence does not support. Setup
// answers (context/port/readiness/editable) come from the profile's single
// app section; incident, checks, agent and limits map one-to-one.
func AnswersFromProfile(prof onboarding.Profile) (ExperimentAnswers, error) {
	var a ExperimentAnswers
	if prof.Single == nil || prof.Single.Build == nil {
		return a, errors.New("profile-driven measurement needs a single-build profile")
	}
	a.Context = prof.Single.Build.Context
	a.Name = prof.Name
	a.Port = prof.Single.Build.Port
	if prof.Single.Health.Path != "" {
		a.ReadinessPath = prof.Single.Health.Path
	}
	if prof.Single.Source != nil {
		a.Editable = append([]string(nil), prof.Single.Source.Editable...)
	}
	a.WritablePaths = append([]string(nil), prof.Single.WritablePaths...)
	a.IncidentID = prof.Incident.ID
	a.IncidentKey = prof.Incident.Key
	a.IncidentValue = prof.Incident.Value
	preserveIDs := map[string]bool{}
	for _, id := range prof.Preserve {
		preserveIDs[id] = true
	}
	for _, ch := range prof.Checks {
		switch {
		case preserveIDs[ch.ID]:
			a.PreservePaths = append(a.PreservePaths, ch.Path)
			a.PreserveCheckIDs = append(a.PreserveCheckIDs, ch.ID)
			a.PreserveBodies = append(a.PreserveBodies, ch.Body)
		case ch.ID == prof.Incident.ExpectedCheck:
			a.BusinessCheckID = ch.ID
			if ch.Type == scenario.CheckCommand {
				a.BusinessCommand = ch.Run
				// The business route still must be confirmed from derived
				// candidates; the command oracle itself names no route.
				a.BusinessPath = ""
			} else {
				a.BusinessPath = ch.Path
			}
		}
	}
	if a.BusinessCheckID == "" {
		return a, errors.New("profile has no business check matching the incident expectedCheck")
	}
	if prof.Agent != nil {
		a.AgentRuntime = prof.Agent.Runtime
		a.Entrypoint = prof.Agent.Entrypoint
		a.AgentTask = prof.Agent.Task
		a.AgentMaxSteps = prof.Agent.MaxSteps
		if prof.Agent.Build != nil {
			a.AgentBuild = prof.Agent.Build.Context
		}
	}
	a.LimitSetup = prof.Limits.Setup.Duration.String()
	a.LimitAgent = prof.Limits.Agent.Duration.String()
	a.LimitManifest = prof.Limits.Manifest.Duration.String()
	a.LimitGrade = prof.Limits.Grade.Duration.String()
	a.LimitTeardown = prof.Limits.Teardown.Duration.String()
	return a, nil
}
