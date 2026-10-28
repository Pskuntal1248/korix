package dataseed

import (
	"errors"
	"github.com/Pskuntal1248/korix/internal/application"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Config is explicit SQLite-only, not a generic SQL or migration command.
type Config struct {
	VerificationPolicy string `yaml:"verification_policy,omitempty" json:"verification_policy,omitempty"`
	Adapter            string `yaml:"adapter" json:"adapter"`
	Service            string `yaml:"service" json:"service"`
	Volume             string `yaml:"volume" json:"volume"`
	Database           string `yaml:"database" json:"database"`
	Fixture            string `yaml:"fixture" json:"fixture"`
}
type Plan struct {
	Config        Config   `json:"config"`
	FixtureSHA256 string   `json:"fixture_sha256"`
	Rows          int      `json:"rows"`
	Prepared      Prepared `json:"-"`
	Mount         string   `json:"mount"`
}

func Prepare(root string, c Config, g application.ComposePlan) (Plan, error) {
	p := Plan{Config: c}
	if c.Adapter != "sqlite-declarative-v1" || !id.MatchString(c.Service) || !id.MatchString(c.Volume) || !path.IsAbs(c.Database) || path.Clean(c.Database) != c.Database || strings.ContainsAny(c.Database, "\x00\r\n") || c.Fixture == "" || path.IsAbs(c.Fixture) || strings.Contains(c.Fixture, `\`) || path.Clean(c.Fixture) != c.Fixture || strings.HasPrefix(c.Fixture, "../") {
		return p, errors.New("invalid explicit SQLite data config")
	}
	found := false
	for _, m := range g.Mounts[c.Service] {
		if m.Volume == c.Volume && !m.ReadOnly && strings.HasPrefix(c.Database, m.Target+"/") {
			if path.Dir(c.Database) != m.Target {
				return p, errors.New("SQLite DB must be directly under admitted volume root")
			}
			p.Mount = m.Target
			found = true
		}
	}
	if !found {
		return p, errors.New("data adapter needs declared writable service volume")
	}
	for svc, mounts := range g.Mounts {
		for _, m := range mounts {
			if svc != c.Service && m.Volume == c.Volume {
				return p, errors.New("seed volume cannot be shared across services")
			}
		}
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return p, e
	}
	defer r.Close()
	f, e := r.Open(filepath.FromSlash(c.Fixture))
	if e != nil {
		return p, e
	}
	defer f.Close()
	prepared, e := Parse(f)
	if e != nil {
		return p, e
	}
	if e := ValidateVerificationPolicy(c.VerificationPolicy, prepared); e != nil {
		return p, e
	}
	p.Prepared = prepared
	p.FixtureSHA256 = prepared.SHA256
	p.Rows = prepared.Rows
	return p, nil
}
