// Package onboarding compiles explicit owned-app inputs into the shared mode1
// scenario. It never guesses business checks, executes metadata or substitutes
// a bundled app when an input is unsupported.
package onboarding

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"go.yaml.in/yaml/v3"
)

const Version = "korix/onboarding-v1alpha1"

// Single is an explicit existing single-container adapter, not language discovery.
type Single struct {
	Source        *sourcerepair.Config `yaml:"source,omitempty"`
	Image         string               `yaml:"image,omitempty"`
	Build         *scenario.Build      `yaml:"build,omitempty"`
	Port          int                  `yaml:"port,omitempty"`
	Health        scenario.Health      `yaml:"health"`
	WritablePaths []string             `yaml:"writable_paths,omitempty"`
}
type Profile struct {
	Stability *scenario.Stability  `yaml:"stability,omitempty"`
	Source    *sourcerepair.Config `yaml:"source,omitempty"`
	Diagnosis *diagnosis.Expected  `yaml:"diagnosis,omitempty"`
	Workload  *scenario.Workload   `yaml:"workload,omitempty"`
	Single    *Single              `yaml:"single,omitempty"`

	APIVersion string             `yaml:"apiVersion"`
	Name       string             `yaml:"name"`
	Compose    string             `yaml:"compose,omitempty"`
	Primary    string             `yaml:"primary,omitempty"`
	Incident   scenario.Incident  `yaml:"incident"`
	Agent      *scenario.Agent    `yaml:"agent"`
	Checks     []scenario.Check   `yaml:"checks"`
	Preserve   []string           `yaml:"preserve,omitempty"`
	Config     *configfile.Config `yaml:"config,omitempty"`
	Data       *scenario.Data     `yaml:"data,omitempty"`
	Restart    []string           `yaml:"restart,omitempty"`
	Limits     scenario.Limits    `yaml:"limits"`
}

// Compiled keeps private generated checks/config separate from the status
// projection. No baseline or injection is performed by compilation.
type Compiled struct {
	Scenario  *scenario.Scenario
	Admission admission.Prepared
}

func plain(n *yaml.Node) error {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return errors.New("onboarding aliases/anchors unsupported")
	}
	for _, c := range n.Content {
		if e := plain(c); e != nil {
			return e
		}
	}
	return nil
}
func Parse(r io.Reader) (Profile, error) {
	var p Profile
	b, e := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if e != nil {
		return p, e
	}
	if len(b) > 1<<20 {
		return p, errors.New("onboarding profile exceeds1MiB")
	}
	var n yaml.Node
	if e = yaml.Unmarshal(b, &n); e != nil {
		return p, e
	}
	if e = plain(&n); e != nil {
		return p, e
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if e = dec.Decode(&p); e != nil {
		return p, e
	}
	var extra any
	if e = dec.Decode(&extra); e != io.EOF {
		return p, errors.New("exactly one onboarding document required")
	}
	return p, nil
}
func Load(path string) (Profile, error) {
	f, e := os.Open(path)
	if e != nil {
		return Profile{}, e
	}
	defer f.Close()
	return Parse(f)
}
func Compile(p Profile, root, policy string) (Compiled, error) {
	var result Compiled
	if p.APIVersion != Version || p.Name == "" {
		return result, errors.New("onboarding needs version and name")
	}
	if p.Agent == nil || len(p.Checks) == 0 || p.Incident.ID == "" || p.Incident.Version == "" || p.Incident.ExpectedCheck == "" {
		return result, errors.New("explicit agent, business checks and pinned incident/symptom binding required")
	}
	// Require explicit preservation instead of generating health-only correctness.
	if len(p.Preserve) == 0 {
		return result, errors.New("at least one explicit unrelated preservation check required")
	}

	app := scenario.App{Config: p.Config, Data: p.Data, Source: p.Source}
	if p.Single != nil {
		if p.Source != nil {
			return result, errors.New("single source belongs in single.source")
		}
		if p.Diagnosis != nil {
			return result, errors.New("authored diagnosis currently requires graph backend")
		}
		if p.Compose != "" || p.Primary != "" {
			return result, errors.New("choose single or compose/primary, not both")
		}
		v := p.Single
		if (v.Image == "") == (v.Build == nil) {
			return result, errors.New("single needs exactly one explicit image or build")
		}
		if v.Health.Path == "" {
			return result, errors.New("single needs explicit HTTP readiness path")
		}
		if v.Build != nil && v.Port != 0 {
			return result, errors.New("build port belongs in build; separate single.port is ambiguous")
		}
		if p.Config != nil || p.Data != nil {
			return result, errors.New("single adapter does not support declared config/data volumes")
		}
		if policy != "" {
			// A single run honors a policy file only when it carries an
			// explicit scored-admission declaration; otherwise a policy
			// must not silently imply resource admission on an unguarded
			// path.
			rp, e := admission.LoadPolicy(policy)
			if e != nil {
				return result, e
			}
			if rp.Scored == nil {
				return result, errors.New("single adapter applies only scored-admission policy; omit runtime-policy")
			}
		}
		app.Source = v.Source
		app.Image = v.Image
		app.Build = v.Build
		app.Port = v.Port
		app.Health = v.Health
		app.WritablePaths = v.WritablePaths
	} else {
		if p.Compose == "" || p.Primary == "" {
			return result, errors.New("compose and primary service required without single")
		}
		rp, e := admission.LoadPolicy(policy)
		if e != nil {
			return result, e
		}
		graph, e := graphbackend.Prepare(root, p.Compose, rp)
		if e != nil {
			return result, e
		}
		port := 0
		readiness := ""
		for _, service := range graph.Application.Services {
			if service.ID == p.Primary {
				port = service.Port
				readiness = service.ReadinessPath
				if service.ReadinessType == "tcp" {
					return result, errors.New("primary requires explicit HTTP readiness")
				}
			}
		}
		if port == 0 || readiness == "" {
			return result, fmt.Errorf("primary %q lacks declared HTTP readiness/port", p.Primary)
		}
		app.Compose = &scenario.Compose{File: p.Compose, Service: p.Primary, Port: port}
		app.Health = scenario.Health{Path: readiness}
	}
	s := &scenario.Scenario{APIVersion: scenario.APIVersion, Kind: scenario.Kind, Metadata: scenario.Metadata{Name: p.Name}, Mode: scenario.ModeIncidentLibrary, App: app, Incident: &p.Incident, Agent: p.Agent, Checks: p.Checks, Preserve: p.Preserve, RestartProbe: p.Restart, Limits: p.Limits, Workload: p.Workload, Stability: p.Stability, Diagnosis: p.Diagnosis}
	var e error
	// Defensive copy and normal parser ensure generated YAML is the same contract
	// accepted later by admit/run. No authority or provider defaults are added.
	raw, e := yaml.Marshal(s)
	if e != nil {
		return result, e
	}
	s, e = scenario.Parse(bytes.NewReader(raw))
	if e != nil {
		return result, e
	}
	admitted, e := admission.Compile(s, root, policy)
	if e != nil {
		return result, e
	}
	result.Scenario = s
	result.Admission = admitted
	return result, nil
}
