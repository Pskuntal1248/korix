package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"reflect"
)

// SQL executes only fixed controller-generated statements over the selected
// container's local socket. No agent/caller host, SQL, role or credential input.
func (b *Backend) postgresSQL(c context.Context, sql string) (string, error) {
	if b.postgresPlan == nil || len(sql) > 2<<20 {
		return "", errors.New("PostgreSQL operation unavailable")
	}
	cfg := b.postgresPlan.Config
	return b.Exec(c, "exec", "korix-app-"+b.RunID+"-"+cfg.Service, "psql", "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", "/var/run/postgresql", "-U", "postgres", "-d", "postgres", "-c", sql)
}
func (b *Backend) verifyPostgresVolume(c context.Context) error {
	cfg := b.postgresPlan.Config
	name := "korix-" + b.RunID + "-" + cfg.Volume
	out, e := b.Exec(c, "volume", "inspect", name)
	var v []struct {
		Name   string
		Labels map[string]string
	}
	if e != nil || len(out) > 8192 || json.Unmarshal([]byte(out), &v) != nil || len(v) != 1 || v[0].Name != name || v[0].Labels[dockercli.LabelRun] != b.RunID || v[0].Labels[dockercli.LabelManaged] != "true" {
		return errors.New("PostgreSQL volume ownership unavailable")
	}
	out, e = b.Exec(c, "container", "inspect", "--format", postgresMountFormat, "korix-app-"+b.RunID+"-"+cfg.Service)
	var mounts []struct {
		Type, Name, Destination string
		RW                      bool
	}
	if e != nil || len(out) > 16384 || json.Unmarshal([]byte(out), &mounts) != nil {
		return errors.New("PostgreSQL live mount evidence unavailable")
	}
	found := false
	for _, m := range mounts {
		if m.Destination == cfg.Mount {
			if found || m.Type != "volume" || m.Name != name || !m.RW {
				return errors.New("PostgreSQL live mount mismatch")
			}
			found = true
		}
	}
	if !found {
		return errors.New("PostgreSQL live data mount absent")
	}
	return nil
}

const postgresMountFormat = "{{json .Mounts}}"

func (b *Backend) seedPostgres(c context.Context) error {
	if e := b.verifyPostgresVolume(c); e != nil {
		return e
	}
	identity, e := postgresdata.InspectServer(c, b.postgresSQL)
	if e != nil {
		return e
	}
	if e = postgresdata.Seed(c, b.postgresPlan.Prepared, b.postgresSQL); e != nil {
		return e
	}
	b.postgresIdentity = &identity
	v, e := b.verifyPostgres(c)
	if e != nil || v == nil || !v.Passed {
		return errors.New("PostgreSQL seed not independently verified")
	}
	b.DataEvidence = &dataseed.Evidence{FixtureSHA256: b.postgresPlan.FixtureSHA256, Rows: b.postgresPlan.Rows, Seeded: true, ContentVerified: true, FreshAttempt: true, Integrity: "direct PostgreSQL schema/rows and retained cluster settings"}
	return nil
}
func (b *Backend) verifyPostgres(c context.Context) (*dataseed.Verification, error) {
	if b.postgresPlan == nil {
		return nil, nil
	}
	if b.postgresEvidenceError != nil {
		return nil, b.postgresEvidenceError
	}
	fail := func(e error) (*dataseed.Verification, error) { b.postgresEvidenceError = e; return nil, e }
	if e := b.verifyPostgresVolume(c); e != nil {
		return fail(e)
	}
	state, e := postgresdata.InspectServer(c, b.postgresSQL)
	if e != nil {
		return fail(e)
	}
	if b.postgresIdentity == nil || !reflect.DeepEqual(state, *b.postgresIdentity) {
		return fail(errors.New("PostgreSQL server identity/settings changed"))
	}
	r, e := postgresdata.Verify(c, b.postgresPlan.Prepared, b.postgresPlan.Config.VerificationPolicy, b.postgresSQL)
	if e != nil {
		return fail(e)
	}
	return &dataseed.Verification{Policy: b.postgresPlan.Config.VerificationPolicy, Verified: r.Verified, Passed: r.Passed, TablesChecked: r.TablesChecked, FixtureSHA256: b.postgresPlan.FixtureSHA256}, nil
}
