// Package sqliterecovery supports one bounded run-owned SQLite archive and
// selected-table loss. It is not a backup service, replication or journal replay.
package sqliterecovery

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"path"
	"regexp"
	"strings"
)

type Config struct {
	Snapshot string `yaml:"snapshot,omitempty" json:"snapshot,omitempty"`
	Service  string `yaml:"service" json:"service"`
	Volume   string `yaml:"volume" json:"volume"`
	Archive  string `yaml:"archive" json:"archive"`
	Table    string `yaml:"table" json:"table"`
}
type Plan struct {
	Config Config        `json:"config"`
	Mount  string        `json:"mount"`
	Data   dataseed.Plan `json:"-"`
	SHA256 string        `json:"sha256"`
}

//go:embed helper.py
var Script string

func Prepare(c Config, g application.ComposePlan, d dataseed.Plan) (Plan, error) {
	p := Plan{Config: c, Data: d}
	if c.Snapshot != "" && c.Snapshot != "before-acknowledged" {
		return p, errors.New("unsupported snapshot timing")
	}
	if c.Service != d.Config.Service || c.Volume == d.Config.Volume || !path.IsAbs(c.Archive) || path.Clean(c.Archive) != c.Archive || strings.ContainsAny(c.Archive, "\x00\r\n") || !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`).MatchString(path.Base(c.Archive)) {
		return p, errors.New("recovery needs distinct archive volume-root file on seeded service")
	}
	if strings.HasSuffix(c.Archive, "-wal") || strings.HasSuffix(c.Archive, "-shm") || strings.HasSuffix(c.Archive, "-journal") {
		return p, errors.New("archive sidecar filename refused")
	}
	table := false
	for _, t := range d.Prepared.Fixture.Tables {
		table = table || t.Name == c.Table
	}
	if !table {
		return p, errors.New("recovery table must be declared in independent data fixture")
	}
	for service, mounts := range g.Mounts {
		for _, m := range mounts {
			if m.Volume == c.Volume {
				if service != c.Service || !m.ReadOnly || path.Dir(c.Archive) != m.Target {
					return p, errors.New("archive volume must be mounted only read-only on seeded service")
				}
				p.Mount = m.Target
			}
		}
	}
	if d.Mount == "" {
		return p, errors.New("seed data mount required")
	}
	if p.Mount == d.Mount || strings.HasPrefix(p.Mount, d.Mount+"/") || strings.HasPrefix(d.Mount, p.Mount+"/") {
		return p, errors.New("archive/data mount roots cannot overlap")
	}
	if p.Mount == "" {
		return p, errors.New("declared read-only recovery volume required")
	}
	b, _ := json.Marshal(c)
	p.SHA256 = fmt.Sprintf("%x", sha256.Sum256(b))
	return p, nil
}

type Event struct {
	State         string `json:"state"`
	ArchiveSHA256 string `json:"archive_sha256"`
}

type Exec func(context.Context, ...string) (string, error)

func Run(c context.Context, p Plan, op, hash string, exec Exec) (string, error) {
	if op != "snapshot" && op != "drop" && op != "missing" && op != "restore" && op != "verify" {
		return "", errors.New("fixed recovery operation required")
	}
	if exec == nil {
		return "", errors.New("recovery executor required")
	}
	if op != "snapshot" && !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(hash) {
		return "", errors.New("verified archive identity required")
	}
	out, e := exec(c, "python3", "-c", Script, p.Data.Config.Database, p.Config.Archive, op, p.Config.Table, hash)
	if e != nil || len(out) > 4096 {
		return "", errors.New("recovery helper unavailable")
	}
	var reply struct {
		Confirmed bool   `json:"confirmed"`
		SHA256    string `json:"sha256"`
	}
	if json.Unmarshal([]byte(out), &reply) != nil || !reply.Confirmed || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(reply.SHA256) || (hash != "" && reply.SHA256 != hash) {
		return "", errors.New("recovery confirmation invalid")
	}
	return reply.SHA256, nil
}
