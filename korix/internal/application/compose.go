package application

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ComposeSubset is deliberately NOT a general Compose loader. It accepts a
// documented local subset without interpolation, env files, includes, merges,
// extensions or external resources. Never pass the original file to Compose.
// It only compiles declarations; no daemon or repository code is executed.
type ComposeSubset struct {
	Services map[string]composeService `yaml:"services"`
	Volumes  map[string]map[string]any `yaml:"volumes,omitempty"`
}
type composeService struct {
	Command      []string          `yaml:"command,omitempty"`
	ReadinessTCP bool              `yaml:"x-korix-readiness-tcp,omitempty"`
	Environment  map[string]string `yaml:"environment,omitempty"`
	Readiness    string            `yaml:"x-korix-readiness,omitempty"`
	Image        string            `yaml:"image,omitempty"`
	Build        *BuildInput       `yaml:"build,omitempty"`
	DependsOn    []string          `yaml:"depends_on,omitempty"`
	// Only explicit container ports, not caller-chosen host exposure.
	Expose    []int     `yaml:"expose,omitempty"`
	Volumes   []string  `yaml:"volumes,omitempty"`
	Resources Resources `yaml:"x-korix-resources,omitempty"`
}
type BuildInput struct {
	Context    string `yaml:"context"`
	Dockerfile string `yaml:"dockerfile,omitempty"`
}
type Mount struct {
	Volume   string `json:"volume"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"read_only"`
}
type ComposePlan struct {
	Application Prepared           `json:"application"`
	Mounts      map[string][]Mount `json:"mounts"`
	// InputDigest pins bytes to the policy decision. The runtime must consume the
	// compiled declaration, not reread or execute the original Compose document.
	InputDigest string `json:"input_digest"`
}

func within(p string) bool {
	return p != "" && !path.IsAbs(p) && p != ".." && !strings.HasPrefix(path.Clean(p), "../") && !strings.ContainsAny(p, "\\\x00\n\r") && !strings.Contains(p, ":")
}
func plainTree(n *yaml.Node) error {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return errors.New("Compose anchors and aliases unsupported")
	}
	if n.Kind == yaml.ScalarNode && (n.Value == "<<" || strings.Contains(n.Value, "$")) {
		return errors.New("Compose merges and interpolation unsupported; supply explicit prepared values")
	}
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "command" {
				cmd := n.Content[i+1]
				if cmd.Kind != yaml.SequenceNode || len(cmd.Content) == 0 {
					return errors.New("command must be explicit nonempty string argv list")
				}
				for _, item := range cmd.Content {
					if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
						return errors.New("command args must be explicit strings")
					}
				}
			}
			if n.Content[i].Value == "environment" {
				env := n.Content[i+1]
				if env.Kind != yaml.MappingNode {
					return errors.New("environment must be explicit literal string mapping")
				}
				for _, item := range env.Content {
					if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
						return errors.New("environment keys/values must be explicit strings")
					}
				}
			}
		}
	}
	for _, c := range n.Content {
		if e := plainTree(c); e != nil {
			return e
		}
	}
	return nil
}

// PrepareCompose rejects unsupported fields rather than dropping their effects.
// Secret/env discovery is a later explicit mapping stage, never environment
// interpolation during discovery. Build contexts still need filesystem checks.
func PrepareCompose(input []byte, p Policy, caps Capabilities) (ComposePlan, error) {
	var out ComposePlan
	var tree yaml.Node
	if e := yaml.Unmarshal(input, &tree); e != nil {
		return out, e
	}
	if e := plainTree(&tree); e != nil {
		return out, e
	}
	dec := yaml.NewDecoder(bytes.NewReader(input))
	dec.KnownFields(true)
	var c ComposeSubset
	if e := dec.Decode(&c); e != nil {
		return out, fmt.Errorf("unsupported Compose subset: %w", e)
	}
	var extra any
	if e := dec.Decode(&extra); e != io.EOF {
		return out, errors.New("exactly one Compose document required")
	}
	for id, options := range c.Volumes {
		if !idRE.MatchString(id) || len(options) > 0 {
			return out, errors.New("only empty run-owned named volume declarations supported")
		}
	}
	services := []Service{}
	out.Mounts = map[string][]Mount{}
	used := map[string]bool{}
	for id, cs := range c.Services {
		s := Service{Command: cs.Command, Environment: cs.Environment, ID: id, Image: cs.Image, DependsOn: cs.DependsOn, State: "ephemeral", Resources: cs.Resources, ReadinessPath: cs.Readiness}
		if cs.ReadinessTCP {
			if cs.Readiness != "" {
				return out, errors.New("choose HTTP or TCP readiness, not both")
			}
			s.ReadinessType = "tcp"
		}
		if len(cs.Expose) > 1 {
			return out, fmt.Errorf("service %s: multiple ports need explicit endpoint mapping", id)
		}
		if len(cs.Expose) == 1 {
			s.Port = cs.Expose[0]
		}
		if cs.Build != nil {
			b := cs.Build
			if b.Dockerfile == "" {
				b.Dockerfile = "Dockerfile"
			}
			if !within(b.Context) || !within(b.Dockerfile) {
				return out, errors.New("build paths must be project-relative")
			}
			s.Build = &Build{Context: path.Clean(b.Context), Dockerfile: path.Clean(b.Dockerfile)}
		}
		targets := map[string]bool{}
		for _, v := range cs.Volumes {
			parts := strings.Split(v, ":")
			if len(parts) < 2 || len(parts) > 3 {
				return out, errors.New("only named-volume:container-path[:ro] mounts supported")
			}
			name, target := parts[0], parts[1]
			if _, ok := c.Volumes[name]; !ok || !idRE.MatchString(name) {
				return out, errors.New("bind, anonymous or undeclared volume rejected")
			}
			if !path.IsAbs(target) || target == "/" || path.Clean(target) != target || strings.ContainsAny(target, "\x00\n\r") || targets[target] {
				return out, errors.New("invalid or duplicate volume target")
			}
			ro := false
			if len(parts) == 3 {
				if parts[2] != "ro" {
					return out, errors.New("volume options unsupported")
				}
				ro = true
			}
			targets[target] = true
			used[name] = true
			out.Mounts[id] = append(out.Mounts[id], Mount{name, target, ro})
			s.State = "run-volume"
		}
		services = append(services, s)
	}
	for v := range c.Volumes {
		if !used[v] {
			return out, fmt.Errorf("unused volume %s", v)
		}
	}
	a, e := Compile(services, p, caps)
	if e != nil {
		return out, e
	}
	out.Application = a
	out.InputDigest = digest(input)
	return out, nil
}
