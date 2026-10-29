// Package application defines the versioned, runtime-neutral application contract.
// Preparation is not deployment, and declarations never grant runtime privileges.
package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
)

const Version = "korix/application-v1alpha1"

type Resources struct {
	MemoryMiB int64   `json:"memory_mib" yaml:"memory_mib"`
	CPU       float64 `json:"cpu" yaml:"cpu"`
	PIDs      int64   `json:"pids" yaml:"pids"`
	TmpfsMiB  int64   `json:"tmpfs_mib" yaml:"tmpfs_mib"`
}
type Build struct {
	Context    string `json:"context"`
	Dockerfile string `json:"dockerfile"`
}
type Service struct {
	Command         []string          `json:"command,omitempty"`
	ReadinessType   string            `json:"readiness_type,omitempty"`
	Environment     map[string]string `json:"-"` // explicit non-secret startup config, never public declaration values
	EnvironmentKeys []string          `json:"environment_keys,omitempty"`
	ReadinessPath   string            `json:"readiness_path,omitempty"`
	ID              string            `json:"id"`
	Image           string            `json:"image,omitempty"`
	Build           *Build            `json:"build,omitempty"`
	Port            int               `json:"port,omitempty"`
	DependsOn       []string          `json:"depends_on,omitempty"`
	Resources       Resources         `json:"resources"`
	WritablePaths   []string          `json:"writable_paths,omitempty"`
	// State is explicit: ephemeral or run-volume; no host path is implied.
	State    string   `json:"state"`
	Required []string `json:"required_capabilities,omitempty"`
}
type Prepared struct {
	APIVersion string    `json:"api_version"`
	Services   []Service `json:"services"`
	// Fingerprint covers the compiled declarations, NOT source/image bytes.
	Fingerprint string `json:"declaration_fingerprint"`
}
type Capabilities map[string]bool

// Policy comes from the operator, not imported project content. Zero is invalid,
// not unlimited. Admission never guesses available Docker VM or disk capacity.
type Policy struct {
	PerService        Resources     `json:"per_service_max"`
	Total             Resources     `json:"application_total_max"`
	Defaults          Resources     `json:"default_service"`
	TrustedLocalBuild bool          `json:"trusted_local_build"`
	Scored            *ScoredPolicy `json:"scored_admission,omitempty"`
}

// ScoredPolicy is the operator's explicit scored-run admission declaration.
// When present, admission refuses any run whose scenario is not bound to a
// measured profile: exact app-setup and workload digest match, a fresh
// measurement timestamp, a matching probed host, and a PreflightScored fit.
// Absent means the run is unmeasured and stays on the existing admission
// path; nothing is inferred on its behalf.
type ScoredPolicy struct {
	CapacityEvidence string `json:"capacity_evidence,omitempty"`

	// MeasuredProfile is the operator-owned capacity.Profile JSON path,
	// resolved relative to this policy file's directory.
	MeasuredProfile string `json:"measured_profile"`
	// Headroom multiplies the measured requirement (1.0..4.0).
	Headroom float64 `json:"headroom"`
	// ExclusiveExperiment declares the machine dedicated to this one
	// experiment; see capacity.PreflightScored.
	ExclusiveExperiment bool `json:"exclusive_experiment"`
	// MaxProfileAgeHours is the operator's freshness budget: admission
	// refuses a profile whose measurement is older. Required, > 0.
	MaxProfileAgeHours int `json:"max_profile_age_hours"`
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func (r Resources) valid() bool {
	return r.MemoryMiB > 0 && r.PIDs > 0 && r.TmpfsMiB > 0 && r.CPU > 0 && !math.IsInf(r.CPU, 0) && !math.IsNaN(r.CPU)
}
func fits(r, m Resources) bool {
	return r.MemoryMiB <= m.MemoryMiB && r.CPU <= m.CPU && r.PIDs <= m.PIDs && r.TmpfsMiB <= m.TmpfsMiB
}
func (p Policy) Validate() error {
	if !p.PerService.valid() || !p.Total.valid() || !p.Defaults.valid() {
		return errors.New("resource policy needs finite positive per-service, total and default budgets")
	}
	if !fits(p.Defaults, p.PerService) || !fits(p.Defaults, p.Total) {
		return errors.New("resource defaults exceed policy")
	}
	if p.Scored != nil {
		if p.Scored.MeasuredProfile == "" || p.Scored.Headroom < 1.0 || p.Scored.Headroom > 4.0 || p.Scored.MaxProfileAgeHours <= 0 {
			return errors.New("scored admission needs a measured profile path, headroom 1.0..4.0 and a positive freshness budget")
		}
	}
	return nil
}

// Compile validates topology and capabilities and fills only operator defaults.
// Input is copied so caller mutations cannot change the compiled declaration.
func Compile(services []Service, p Policy, caps Capabilities) (Prepared, error) {
	var out Prepared
	if err := p.Validate(); err != nil {
		return out, err
	}
	if len(services) == 0 {
		return out, errors.New("application needs services")
	}
	data, err := json.Marshal(services)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(data, &out.Services); err != nil {
		return out, err
	}
	out.APIVersion = Version
	ids := map[string]bool{}
	var total Resources
	for i := range out.Services {
		s := &out.Services[i]
		if e := ValidateCommand(s.Command); e != nil {
			return Prepared{}, e
		}
		s.Environment = map[string]string{}
		s.EnvironmentKeys = nil
		if e := ValidateEnvironment(services[i].Environment); e != nil {
			return Prepared{}, e
		}
		for k, v := range services[i].Environment {
			s.Environment[k] = v
			s.EnvironmentKeys = append(s.EnvironmentKeys, k)
		}
		sort.Strings(s.EnvironmentKeys)
		if !idRE.MatchString(s.ID) || ids[s.ID] {
			return Prepared{}, fmt.Errorf("invalid or duplicate service %q", s.ID)
		}
		if s.ReadinessType != "" && s.ReadinessType != "tcp" {
			return Prepared{}, errors.New("unsupported readiness type")
		}
		if s.ReadinessType == "tcp" && (s.ReadinessPath != "" || s.Port < 1) {
			return Prepared{}, errors.New("TCP readiness requires one port and no HTTP path")
		}
		ids[s.ID] = true
		if (s.Image == "") == (s.Build == nil) {
			return Prepared{}, fmt.Errorf("service %s needs exactly one image or build", s.ID)
		}
		if s.Port < 0 || s.Port > 65535 {
			return Prepared{}, fmt.Errorf("service %s has invalid port", s.ID)
		}
		if s.State != "ephemeral" && s.State != "run-volume" {
			return Prepared{}, fmt.Errorf("service %s needs explicit state policy", s.ID)
		}
		if s.Build != nil {
			if !p.TrustedLocalBuild {
				return Prepared{}, errors.New("local build requires operator trust; Docker build is not a hostile-code sandbox")
			}
			if !caps["build.local"] {
				return Prepared{}, errors.New("runtime lacks build.local")
			}
			if s.Build.Context == "" || s.Build.Dockerfile == "" {
				return Prepared{}, errors.New("build context and Dockerfile required")
			}
		}
		for _, r := range s.Required {
			if !caps[r] {
				return Prepared{}, fmt.Errorf("service %s requires unsupported capability %s", s.ID, r)
			}
		}
		if s.State == "run-volume" && !caps["storage.run-volume"] {
			return Prepared{}, errors.New("runtime lacks run-owned volume support")
		}
		if s.Resources == (Resources{}) {
			s.Resources = p.Defaults
		}
		if !s.Resources.valid() || !fits(s.Resources, p.PerService) {
			return Prepared{}, fmt.Errorf("service %s resources exceed policy or are incomplete", s.ID)
		}
		// Admission subtraction before addition avoids integer overflow.
		remaining := Resources{p.Total.MemoryMiB - total.MemoryMiB, p.Total.CPU - total.CPU, p.Total.PIDs - total.PIDs, p.Total.TmpfsMiB - total.TmpfsMiB}
		if !fits(s.Resources, remaining) {
			return Prepared{}, errors.New("application resources exceed total policy")
		}
		total.MemoryMiB += s.Resources.MemoryMiB
		total.CPU += s.Resources.CPU
		total.PIDs += s.Resources.PIDs
		total.TmpfsMiB += s.Resources.TmpfsMiB
		sort.Strings(s.DependsOn)
		sort.Strings(s.Required)
	}
	// Dependencies must resolve and be acyclic, independent of input ordering.
	graph := map[string][]string{}
	for _, s := range out.Services {
		for _, d := range s.DependsOn {
			if !ids[d] {
				return Prepared{}, fmt.Errorf("service %s depends on missing %s", s.ID, d)
			}
		}
		graph[s.ID] = s.DependsOn
	}
	marks := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		if marks[id] == 1 {
			return false
		}
		if marks[id] == 2 {
			return true
		}
		marks[id] = 1
		for _, d := range graph[id] {
			if !visit(d) {
				return false
			}
		}
		marks[id] = 2
		return true
	}
	for id := range graph {
		if !visit(id) {
			return Prepared{}, errors.New("cyclic service dependencies")
		}
	}
	sort.Slice(out.Services, func(i, j int) bool { return out.Services[i].ID < out.Services[j].ID })
	// Values affect identity without being included in declaration output.
	envs := map[string]map[string]string{}
	for _, s := range out.Services {
		envs[s.ID] = s.Environment
	}
	b, _ := json.Marshal(struct {
		Declaration Prepared
		Environment map[string]map[string]string
	}{out, envs})
	sum := sha256.Sum256(b)
	out.Fingerprint = hex.EncodeToString(sum[:])
	return out, nil
}
