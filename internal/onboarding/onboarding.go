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
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

const Version = "korix/onboarding-v1alpha1"

type Profile struct {
	APIVersion string             `yaml:"apiVersion"`
	Name       string             `yaml:"name"`
	Compose    string             `yaml:"compose"`
	Primary    string             `yaml:"primary"`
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
	if p.APIVersion != Version || p.Name == "" || p.Compose == "" || p.Primary == "" {
		return result, errors.New("onboarding needs version, name, compose and primary service")
	}
	if p.Agent == nil || len(p.Checks) == 0 || p.Incident.ID == "" || p.Incident.Version == "" || p.Incident.ExpectedCheck == "" {
		return result, errors.New("explicit agent, business checks and pinned incident/symptom binding required")
	}
	// Require explicit preservation instead of generating health-only correctness.
	if len(p.Preserve) == 0 {
		return result, errors.New("at least one explicit unrelated preservation check required")
	}
	rp, e := admission.LoadPolicy(policy)
	if e != nil {
		return result, e
	}
	// Use the owning runtime compiler, not a second Compose implementation.
	graph, e := graphbackend.Prepare(root, p.Compose, rp)
	if e != nil {
		return result, e
	}
	port := 0
	path := ""
	for _, service := range graph.Application.Services {
		if service.ID == p.Primary {
			port = service.Port
			path = service.ReadinessPath
			if service.ReadinessType == "tcp" {
				return result, errors.New("primary requires explicit HTTP readiness")
			}
		}
	}
	if port == 0 || path == "" {
		return result, fmt.Errorf("primary %q lacks declared HTTP readiness/port", p.Primary)
	}
	s := &scenario.Scenario{APIVersion: scenario.APIVersion, Kind: scenario.Kind, Metadata: scenario.Metadata{Name: p.Name}, Mode: scenario.ModeIncidentLibrary, App: scenario.App{Compose: &scenario.Compose{File: p.Compose, Service: p.Primary, Port: port}, Health: scenario.Health{Path: path}, Config: p.Config, Data: p.Data}, Incident: &p.Incident, Agent: p.Agent, Checks: p.Checks, Preserve: p.Preserve, RestartProbe: p.Restart, Limits: p.Limits}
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
