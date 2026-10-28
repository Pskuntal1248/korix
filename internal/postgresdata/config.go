package postgresdata

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
)

// Config deliberately admits only a synthetic no-secret local-socket database.
// It cannot choose an external host/DSN, password file or arbitrary SQL script.
type Config struct {
	Service            string `yaml:"service" json:"service"`
	Volume             string `yaml:"volume" json:"volume"`
	Mount              string `yaml:"mount" json:"mount"`
	Fixture            string `yaml:"fixture" json:"fixture"`
	VerificationPolicy string `yaml:"verification_policy" json:"verification_policy"`
}

func ValidateConfig(c Config, g application.ComposePlan, primary string) error {
	id := regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	if !id.MatchString(c.Service) || !id.MatchString(c.Volume) || c.Service == primary || c.Mount != "/var/lib/postgresql/data" || c.Fixture == "" || path.IsAbs(c.Fixture) || path.Clean(c.Fixture) != c.Fixture || strings.HasPrefix(c.Fixture, "../") || strings.ContainsAny(c.Fixture, "\\\x00\r\n") || (c.VerificationPolicy != "exact" && c.VerificationPolicy != "preserve-original") {
		return errors.New("explicit bounded PostgreSQL graph configuration required")
	}
	found := false
	for _, s := range g.Application.Services {
		if s.ID == c.Service {
			found = true
			if s.ReadinessType != "tcp" || s.Port != 5432 || len(s.DependsOn) != 0 || s.Build != nil || s.Image != "postgres:16-alpine" {
				return errors.New("initial PostgreSQL adapter requires explicit postgres16 fixture service")
			}
			if len(s.Environment) != 3 || s.Environment["POSTGRES_HOST_AUTH_METHOD"] != "trust" || s.Environment["POSTGRES_USER"] != "postgres" || s.Environment["POSTGRES_DB"] != "postgres" || len(s.Command) != 0 {
				return errors.New("initial PostgreSQL adapter only admits no-secret synthetic local role/database")
			}
		}
	}
	if !found {
		return errors.New("PostgreSQL service absent")
	}
	if len(g.Mounts[c.Service]) != 1 {
		return errors.New("PostgreSQL service requires exactly one declared data mount")
	}
	mount := false
	for svc, ms := range g.Mounts {
		for _, m := range ms {
			if m.Volume == c.Volume {
				if svc != c.Service || m.Target != c.Mount || m.ReadOnly {
					return errors.New("exclusive declared PostgreSQL volume required")
				}
				mount = true
			}
		}
	}
	if !mount {
		return errors.New("PostgreSQL data volume missing")
	}
	return nil
}

type Plan struct {
	Config        Config            `json:"config"`
	FixtureSHA256 string            `json:"fixture_sha256"`
	Rows          int               `json:"rows"`
	Prepared      dataseed.Prepared `json:"-"`
}

func Prepare(root string, c Config, g application.ComposePlan, primary string) (Plan, error) {
	p := Plan{Config: c}
	if e := ValidateConfig(c, g, primary); e != nil {
		return p, e
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return p, e
	}
	defer r.Close()
	parts := strings.Split(c.Fixture, "/")
	for i := range parts {
		st, e := r.Lstat(strings.Join(parts[:i+1], "/"))
		if e != nil || st.Mode()&os.ModeSymlink != 0 {
			return p, errors.New("regular PostgreSQL fixture path required")
		}
	}
	f, e := r.Open(c.Fixture)
	if e != nil {
		return p, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if e != nil || len(b) > 1<<20 {
		return p, errors.New("PostgreSQL fixture exceeds bound")
	}
	var header struct {
		APIVersion string `json:"api_version"`
	}
	if json.Unmarshal(b, &header) != nil || header.APIVersion != "korix/postgres-fixture-v1alpha1" {
		return p, errors.New("explicit PostgreSQL fixture version required")
	}
	// Common typed fixture representation is internal. Public PG input has its
	// own version and never silently treats SQLite schema as PostgreSQL support.
	var fixture dataseed.Fixture
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&fixture) != nil {
		return p, errors.New("strict PostgreSQL fixture required")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return p, errors.New("one fixture required")
	}
	canonical, _ := json.Marshal(fixture)
	h := sha256.Sum256(canonical)
	fixture.APIVersion = dataseed.Version
	b, _ = json.Marshal(fixture)
	p.Prepared, e = dataseed.Parse(bytes.NewReader(b))
	if e != nil {
		return p, e
	}
	if e = checked(p.Prepared); e != nil {
		return p, e
	}
	p.FixtureSHA256 = hex.EncodeToString(h[:])
	p.Rows = p.Prepared.Rows
	return p, nil
    }
