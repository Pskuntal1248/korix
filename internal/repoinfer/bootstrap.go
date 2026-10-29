package repoinfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Digest is the canonical SHA256 of a proposal's JSON encoding. The owner
// reviews `korix assess` output and confirms exactly this digest before any
// execution; bootstrap refuses anything else.
func (p Proposal) Digest() (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// BaselineAnswers carries the operator decisions inference cannot make. An
// empty answer for an unresolved blocking value is an error, not a guess.
type BaselineAnswers struct {
	// Context is the build context path relative to the project root.
	Context string
	// Name is the operator-chosen baseline name.
	Name string
	// Port overrides an uncertain inferred container port.
	Port int
	// ReadinessPath overrides an uncertain inferred readiness path.
	ReadinessPath string
	// BusinessPath is the operator-confirmed route that exercises the app's
	// real stack (for example a page that hits its database). Inference can
	// never prove one; it is required, never defaulted to the readiness path.
	BusinessPath string
	// BusinessStatus is the expected HTTP status on BusinessPath (default 200).
	BusinessStatus int
}

// resolveAppBasics is the shared port/readiness/blocking-question resolution
// used by every confirmed translation of a proposal. It refuses unresolved
// blocking values instead of guessing.
func (p Proposal) resolveAppBasics(portOverride int, readinessOverride string) (int, string, error) {
	var blocking []string
	for _, w := range p.Warnings {
		if w.Blocking {
			blocking = append(blocking, w.Issue+": "+w.Evidence)
		}
	}
	if len(blocking) > 0 {
		return 0, "", fmt.Errorf("existing Dockerfile has blocking safety findings: %s", strings.Join(blocking, "; "))
	}
	port := 0
	switch {
	case p.Port != nil && p.Port.Certain:
		n, e := strconv.Atoi(p.Port.Value)
		if e != nil || n <= 0 || n > 65535 {
			return 0, "", fmt.Errorf("inferred port %q is not a usable container port", p.Port.Value)
		}
		port = n
	case portOverride > 0 && portOverride <= 65535:
		port = portOverride
	default:
		return 0, "", errors.New("container port unresolved: answer the inference port question explicitly")
	}
	readiness := ""
	switch {
	case p.ReadinessPath != nil && p.ReadinessPath.Certain:
		readiness = p.ReadinessPath.Value
	case readinessOverride != "":
		readiness = readinessOverride
	default:
		return 0, "", errors.New("HTTP readiness path unresolved: answer the inference readiness question explicitly")
	}
	if !strings.HasPrefix(readiness, "/") {
		return 0, "", fmt.Errorf("readiness path %q must be an absolute URL path", readiness)
	}
	for _, q := range p.Questions {
		if !q.Blocking {
			continue
		}
		if q.ID == "port" && port > 0 {
			continue
		}
		if q.ID == "readiness" && readiness != "" {
			continue
		}
		return 0, "", fmt.Errorf("blocking inference question %q is unanswered: %s", q.ID, q.Ask)
	}
	if len(p.Files) == 0 {
		return 0, "", errors.New("proposal has no source file snapshot to admit")
	}
	return port, readiness, nil
}

// BaselineScenario translates a confirmed proposal into the baseline
// measurement scenario: build and start the app, prove readiness, run one
// operator-confirmed business operation, grade, tear down. No fault is
// injected and no agent runs. It never fills experiment sections; bootstrap
// measures, it does not author experiments.
func (p Proposal) BaselineScenario(a BaselineAnswers) (scenario.Scenario, error) {
	var s scenario.Scenario
	if a.Context == "" || a.Name == "" {
		return s, errors.New("build context and baseline name are operator decisions, not inferred")
	}
	if a.BusinessPath == "" {
		return s, errors.New("business path is an operator decision: inference never proves a business route from repository metadata")
	}
	if !strings.HasPrefix(a.BusinessPath, "/") {
		return s, fmt.Errorf("business path %q must be an absolute URL path", a.BusinessPath)
	}
	port, readiness, err := p.resolveAppBasics(a.Port, a.ReadinessPath)
	if err != nil {
		return s, err
	}
	status := a.BusinessStatus
	if status == 0 {
		status = 200
	}
	s = scenario.Scenario{
		APIVersion: "korix/v1alpha1",
		Kind:       "Scenario",
		Metadata: scenario.Metadata{
			Name:        a.Name,
			Description: "bootstrap baseline: build, readiness and one operator-confirmed business operation; no fault, no agent",
		},
		Mode: scenario.ModeBaseline,
		// No App.Source: source repair is an agent-mode concern; a baseline
		// only builds, observes and grades the app as committed.
		App: scenario.App{
			Build:         &scenario.Build{Context: a.Context, Port: port},
			WritablePaths: append([]string(nil), p.WritablePaths...),
			Health:        scenario.Health{Path: readiness},
		},
		Checks: []scenario.Check{{
			ID:     "baseline-business",
			Type:   scenario.CheckHTTP,
			Path:   a.BusinessPath,
			Status: status,
		}},
	}
	// The load window must measure exercised business traffic, not a timed
	// wait: the single business check spans the run at a bounded 1/s rate.
	s.Workload = &scenario.Workload{
		DuringRepair:     true,
		MaxDuringSamples: 120,
		Checks:           []string{"baseline-business"},
		Samples:          2,
		Interval:         scenario.Duration{Duration: time.Second},
	}
	// Bounded phases so a stuck build or app cannot hang the measurement.
	s.Limits.Setup.Duration = 2 * time.Minute
	s.Limits.Grade.Duration = time.Minute
	s.Limits.Teardown.Duration = time.Minute
	if p.ExistingDockerfile != "" && p.ExistingDockerfile != "Dockerfile" {
		s.App.Build.Dockerfile = p.ExistingDockerfile
	}
	return s, nil
}
