package dataseed

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"path"
	"strings"
)

//go:embed apply.py
var Script string

// Target must be selected only by graph admission: service+run-owned writable
// volume mount, database path strictly inside it, seed before app begins serving.
// This structural check does not independently prove Docker resource ownership.
type Target struct {
	Service, Volume, Mount, Database, RunID string
	ReadOnly                                bool
}

func (t Target) Validate() error {
	if !id.MatchString(t.Service) || t.ReadOnly || t.RunID == "" || !strings.HasPrefix(t.Volume, "korix-"+t.RunID+"-") || t.Mount == "/" || !path.IsAbs(t.Mount) || path.Clean(t.Mount) != t.Mount || path.Clean(t.Database) != t.Database || !strings.HasPrefix(t.Database, t.Mount+"/") || strings.ContainsAny(t.Database, "\x00\r\n") {
		return errors.New("data target must be admitted writable run-owned volume and contained clean database path")
	}
	return nil
}

type Evidence struct {
	FixtureSHA256   string `json:"fixture_sha256"`
	Rows            int    `json:"rows"`
	Seeded          bool   `json:"seeded"`
	Integrity       string `json:"integrity"`
	ContentVerified bool   `json:"content_verified"`
	FreshAttempt    bool   `json:"fresh_attempt"`
}

// Exec runs a fixed argv inside the previously admitted container. It must
// preserve resource/volume ownership, use no shell and bound stdout/stderr.
type Exec func(context.Context, ...string) (string, error)

func Apply(ctx context.Context, t Target, p Prepared, exec Exec) (Evidence, error) {
	evidence := Evidence{FixtureSHA256: p.SHA256, Rows: p.Rows}
	if e := t.Validate(); e != nil {
		return evidence, e
	}
	if exec == nil || len(p.SHA256) != 64 {
		return evidence, errors.New("prepared fixture and in-container executor required")
	}
	b, e := json.Marshal(p.Fixture)
	if e != nil {
		return evidence, e
	}
	checked, e := Parse(bytes.NewReader(b))
	if e != nil || checked.SHA256 != p.SHA256 || checked.Rows != p.Rows {
		return evidence, errors.New("prepared fixture changed or invalid")
	}
	out, e := exec(ctx, "python3", "-c", Script, t.Database, string(b))
	if e != nil {
		return evidence, errors.New("data seed failed; fresh state not proven")
	}
	if len(out) > 4096 {
		return evidence, errors.New("data seed response oversized")
	}
	var r struct {
		Seeded          bool   `json:"seeded"`
		ContentVerified bool   `json:"content_verified"`
		Rows            int    `json:"rows"`
		Integrity       string `json:"integrity"`
	}
	if json.Unmarshal([]byte(out), &r) != nil || !r.Seeded || !r.ContentVerified || r.Rows != p.Rows || r.Integrity != "ok" {
		return evidence, errors.New("data seed confirmation invalid")
	}
	evidence.Seeded = true
	evidence.ContentVerified = true
	evidence.Integrity = "ok"
	evidence.FreshAttempt = true
	return evidence, nil
}
