package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"go.yaml.in/yaml/v3"
)

// UnmarshalYAML parses "90s", "5m" and similar.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return fmt.Errorf("line %d: duration must be a string like \"90s\"", n.Line)
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("line %d: invalid duration %q", n.Line, s)
	}
	if v < 0 {
		return fmt.Errorf("line %d: duration %q is negative", n.Line, s)
	}
	d.Duration = v
	return nil
}

// MarshalYAML writes a duration back as a string.
func (d Duration) MarshalYAML() (any, error) { return d.String(), nil }

// Parse reads one scenario. Unknown fields are errors, so a typo such as
// "heatlh" fails loudly instead of silently disabling a check.
func Parse(r io.Reader) (*Scenario, error) {
	data, err := io.ReadAll(io.LimitReader(r, 1<<20+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, errors.New("scenario file is larger than 1 MiB")
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("scenario file is empty")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	// Anchors and aliases add nothing a scenario needs and enable expansion
	// tricks, so they are rejected before decoding into the struct.
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse scenario: %w", err)
	}
	if line := findAlias(&root); line > 0 {
		return nil, fmt.Errorf("parse scenario: line %d: YAML anchors and aliases are not allowed", line)
	}
	var s Scenario
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("parse scenario: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, errors.New("scenario file must contain a single YAML document")
	}
	return &s, nil
}

// Load parses the file at path.
func Load(path string) (*Scenario, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

// findAlias returns the line of the first anchor or alias, or 0.
func findAlias(n *yaml.Node) int {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return n.Line
	}
	for _, c := range n.Content {
		if l := findAlias(c); l > 0 {
			return l
		}
	}
	return 0
}
