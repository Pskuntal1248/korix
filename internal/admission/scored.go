package admission

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// ProbeHost is the live host probe used by scored admission. It is a test
// seam: package tests and joined integration tests override it; production
// code paths always get the live probe.
var ProbeHost = capacity.ProbeLive

// gateScored enforces the operator's scored-admission declaration before any
// run effect. Fail-closed: an unbound, stale, mismatched, incomplete or
// non-fitting profile refuses admission with every reason named; nothing is
// substituted, inferred or promoted on the run's behalf. Under an
// exclusive-experiment declaration it also returns the per-container hard
// caps (measured peaks times headroom) the run path must enforce; without
// the declaration the pressure unknown stands and the run is refused.
func gateScored(s *scenario.Scenario, sp application.ScoredPolicy, policyDir, scenarioRoot string) (*ScoredEnforcement, error) {
	path := sp.MeasuredProfile
	if !filepath.IsAbs(path) {
		path = filepath.Join(policyDir, path)
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, fmt.Errorf("scored admission: measured profile unreadable: %v", e)
	}
	defer f.Close()
	var prof capacity.Profile
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	d.DisallowUnknownFields()
	if e = d.Decode(&prof); e != nil {
		return nil, fmt.Errorf("scored admission: measured profile invalid: %v", e)
	}
	var x any
	if d.Decode(&x) != io.EOF {
		return nil, errors.New("scored admission: one measured profile document required")
	}
	if e = capacity.ValidateMeasured(prof); e != nil {
		return nil, fmt.Errorf("scored admission: %v", e)
	}
	appSHA, e := scenario.AppDigest(s.App)
	if e != nil {
		return nil, e
	}
	if appSHA != prof.AppSHA256 {
		return nil, errors.New("scored admission: scenario app setup does not match the measured profile; re-measure this exact setup")
	}
	wSHA, e := scenario.WorkloadDigest(s.Workload)
	if e != nil {
		return nil, e
	}
	if wSHA != prof.WorkloadSHA256 {
		return nil, errors.New("scored admission: scenario workload does not match the measured load window; re-measure under this workload")
	}
	// The measurement must bind the actual source/build inputs, not merely
	// unchanged config paths. Declared inputs are content-hashed on both
	// sides; a scenario with none matches only a profile measured with none.
	var inputs []string
	inputRoot := scenarioRoot
	if s.App.Source != nil {
		inputs = s.App.Source.Inputs
		if s.App.Build != nil {
			inputRoot = filepath.Join(scenarioRoot, s.App.Build.Context)
		}
	}
	inSHA, e := scenario.InputsDigest(inputRoot, inputs)
	if e != nil {
		return nil, fmt.Errorf("scored admission: %v", e)
	}
	if inSHA != prof.InputsSHA256 {
		return nil, errors.New("scored admission: scenario source/build inputs do not match the measured content; re-measure this exact source")
	}
	measuredAt, _ := time.Parse(time.RFC3339, prof.MeasuredAt)
	if time.Since(measuredAt) > time.Duration(sp.MaxProfileAgeHours)*time.Hour {
		return nil, fmt.Errorf("scored admission: measured profile is stale (measured %s, budget %dh)", prof.MeasuredAt, sp.MaxProfileAgeHours)
	}
	h := ProbeHost()
	if sp.CapacityEvidence != "" {
		evidencePath := sp.CapacityEvidence
		if !filepath.IsAbs(evidencePath) {
			evidencePath = filepath.Join(policyDir, evidencePath)
		}
		var e error
		h, e = capacity.ReadDiskEvidence(h, evidencePath)
		if e != nil {
			return nil, fmt.Errorf("scored admission: %v", e)
		}
	}
	host := capacity.HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, DockerDaemon: h.Docker != nil}
	if h.Docker != nil {
		host.DaemonID = h.Docker.DaemonID
		host.MemTotalMiB = h.Docker.MemoryMiB
		host.DesktopVM = h.Docker.DesktopVM
		host.ServerVersion = h.Docker.ServerVersion
		host.OSType = h.Docker.OSType
		host.DataRoot = h.Docker.DataRoot
	}
	if host != prof.Host {
		return nil, fmt.Errorf("scored admission: host differs from the measurement host (%+v != %+v); re-measure here", host, prof.Host)
	}
	dec, e := capacity.PreflightScored(h, prof, capacity.Policy{
		Headroom:               sp.Headroom,
		ExclusiveExperiment:    sp.ExclusiveExperiment,
		UsageProbedAtAdmission: true,
	})
	if e != nil {
		return nil, fmt.Errorf("scored admission: %v", e)
	}
	if len(dec.Shortfalls) > 0 || len(dec.Inconclusive) > 0 {
		return nil, fmt.Errorf("scored admission refused: shortfalls [%s] inconclusive [%s]",
			strings.Join(dec.Shortfalls, "; "), strings.Join(dec.Inconclusive, "; "))
	}
	if !sp.ExclusiveExperiment {
		return nil, nil
	}
	// The exclusive declaration is true only if the run path enforces hard
	// caps equal to the measured requirement: app services at summed peaks
	// and the agent at its bound, each times the operator headroom.
	var appMiB int64
	for _, svc := range prof.Services {
		appMiB += svc.PeakWorkingSetMiB
	}
	enf := &ScoredEnforcement{
		AppMiB:   int64(float64(appMiB) * sp.Headroom),
		AgentMiB: int64(float64(prof.AgentWorkingSetMiB) * sp.Headroom),
	}
	if enf.AppMiB <= 0 || enf.AgentMiB <= 0 {
		return nil, errors.New("scored admission: measured peaks cannot produce positive hard caps")
	}
	return enf, nil
}
