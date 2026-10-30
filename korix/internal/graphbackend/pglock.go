package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/pglock"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"strings"
	"time"
)

func (b *Backend) injectPostgresLock(c context.Context, f scenario.Fault) (v runner.Injection, err error) {
	v.FaultID = f.ID
	if b.lockContract == nil || b.postgresPlan == nil || b.lockHolder != nil || b.lockErr != nil || b.LockSink == nil {
		return v, errors.New("lock declaration unavailable")
	}
	defer func() {
		if err != nil {
			b.lockErr = errors.New("lock injection uncertain")
		}
	}()
	before, e := b.VerifySeededData(c)
	if e != nil || before == nil || !before.Passed {
		return v, errors.New("intact data required before lock")
	}
	if e = b.LockSink(pglock.Event{State: "lock_intent"}); e != nil {
		return v, e
	}
	sql, e := b.lockContract.HoldSQL(b.postgresPlan.Prepared)
	if e != nil {
		return v, e
	}
	_, e = b.Exec(c, "exec", "-d", "korix-app-"+b.RunID+"-"+b.postgresPlan.Config.Service, "psql", "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", "/var/run/postgresql", "-U", "postgres", "-d", "postgres", "-c", sql)
	if e != nil {
		return v, e
	}
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		h, e := b.lockContract.Inspect(c, b.postgresPlan.Prepared, b.postgresSQL)
		if e == nil {
			b.lockHolder = &h
			break
		}
		select {
		case <-c.Done():
			return v, c.Err()
		case <-deadline.C:
			return v, errors.New("lock holder unconfirmed")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if status, e := b.lockContract.Probe(c, b.postgresPlan.Prepared, b.postgresSQL); e != nil || status != "blocked" {
		return v, errors.New("lock effect unconfirmed")
	}
	if e = b.LockSink(pglock.Event{State: "lock_confirmed", Holder: b.lockHolder}); e != nil {
		return v, e
	}
	v.Applied = true
	v.Evidence = "run-owned exclusive PostgreSQL table lock and blocked direct read confirmed; rows in that table temporarily unobservable"
	return v, nil
}
func (b *Backend) PostgresLockStatus(c context.Context, id string) (string, error) {
	if b.lockContract == nil || b.postgresPlan == nil || id != b.postgresPlan.Config.Service || b.lockHolder == nil || b.lockErr != nil {
		return "", errors.New("declared lock unavailable")
	}
	h, e := b.lockContract.Inspect(c, b.postgresPlan.Prepared, b.postgresSQL)
	if e != nil {
		return "", e
	}
	if h != *b.lockHolder {
		return "", errors.New("holder changed")
	}
	if e = b.verifyPostgresVolume(c); e != nil {
		return "", e
	}
	if status, e := b.lockContract.Probe(c, b.postgresPlan.Prepared, b.postgresSQL); e != nil || status != "blocked" {
		return "", errors.New("read blocking unconfirmed")
	}
	return `{"exclusive_lock":true,"run_owned_holder":true,"table_read_blocked":true}`, nil
}
func (b *Backend) ReleasePostgresLock(c context.Context, id string) (note string, err error) {
	if b.lockAttempted || b.lockErr != nil || b.lockContract == nil || b.postgresPlan == nil || id != b.postgresPlan.Config.Service || b.lockHolder == nil || b.LockSink == nil {
		return "", errors.New("one confirmed declared lock release required")
	}
	if e := b.verifyPostgresVolume(c); e != nil {
		b.lockErr = e
		return "", e
	}
	state, e := postgresdata.InspectServer(c, b.postgresSQL)
	if e != nil || b.postgresIdentity == nil || state != *b.postgresIdentity {
		b.lockErr = errors.New("PG identity changed before release")
		return "", b.lockErr
	}
	b.lockAttempted = true
	defer func() {
		if err != nil {
			b.lockErr = failure.New(failure.Environment, "postgres_lock_evidence_unavailable", errors.New("lock release uncertain; no retry"))
		}
	}()
	if e := b.LockSink(pglock.Event{State: "release_intent", Holder: b.lockHolder}); e != nil {
		return "", e
	}
	if e := b.lockContract.Release(c, b.postgresPlan.Prepared, *b.lockHolder, b.postgresSQL); e != nil {
		return "", e
	}
	if status, e := b.lockContract.Probe(c, b.postgresPlan.Prepared, b.postgresSQL); e != nil || status != "readable" {
		return "", errors.New("post-release readability unverified")
	}
	b.lockReleased = true
	if e := b.LockSink(pglock.Event{State: "release_confirmed", Holder: b.lockHolder}); e != nil {
		return "", e
	}
	return "exact run-owned table lock holder released; independent data and business checks still required", nil
}

// Fault-only scoped observation explicitly defers the locked table's rows.
// It never substitutes a count/metadata check for final original/ACK contents.
func (b *Backend) verifyLockedFaultData(c context.Context) (*dataseed.Verification, error) {
	if b.lockErr != nil || b.lockContract == nil || b.lockHolder == nil {
		return nil, errors.New("confirmed fault lock unavailable")
	}
	h, e := b.lockContract.Inspect(c, b.postgresPlan.Prepared, b.postgresSQL)
	if e != nil || h != *b.lockHolder {
		return nil, errors.New("fault holder changed")
	}
	if status, e := b.lockContract.Probe(c, b.postgresPlan.Prepared, b.postgresSQL); e != nil || status != "blocked" {
		return nil, errors.New("fault no longer blocked")
	}
	if e = b.verifyPostgresVolume(c); e != nil {
		return nil, e
	}
	state, e := postgresdata.InspectServer(c, b.postgresSQL)
	if e != nil || b.postgresIdentity == nil || state != *b.postgresIdentity {
		return nil, errors.New("PG identity/settings changed")
	}
	fixture := b.postgresPlan.Prepared.Fixture
	fixture.Tables = nil
	for _, t := range b.postgresPlan.Prepared.Fixture.Tables {
		if t.Name != b.lockContract.Table {
			fixture.Tables = append(fixture.Tables, t)
		}
	}
	raw, _ := json.Marshal(fixture)
	p, e := dataseed.Parse(strings.NewReader(string(raw)))
	if e != nil {
		return nil, e
	}
	r, e := postgresdata.Verify(c, p, b.postgresPlan.Config.VerificationPolicy, b.postgresSQL)
	if e != nil {
		return nil, e
	}
	return &dataseed.Verification{FaultScope: &dataseed.FaultScope{Verified: r.Verified, Passed: r.Passed, TablesChecked: r.TablesChecked, TemporarilyUnobserved: 1}, Reason: "confirmed_postgres_lock_rows_deferred", Policy: b.postgresPlan.Config.VerificationPolicy, FixtureSHA256: b.postgresPlan.FixtureSHA256}, nil
}

// RepairReady distinguishes confirmed still-blocked repair from an unavailable
// full-content oracle. No row contents are claimed when the lock remains.
func (b *Backend) RepairReady(c context.Context) (bool, error) {
	if b.lockContract == nil {
		return true, nil
	}
	if b.lockErr != nil {
		return false, b.lockErr
	}
	if b.lockReleased {
		return true, nil
	}
	if b.lockHolder == nil {
		return false, errors.New("lock identity missing")
	}
	if e := b.verifyPostgresVolume(c); e != nil {
		return false, e
	}
	h, e := b.lockContract.Inspect(c, b.postgresPlan.Prepared, b.postgresSQL)
	if e != nil || h != *b.lockHolder {
		return false, errors.New("unreleased lock identity changed")
	}
	status, e := b.lockContract.Probe(c, b.postgresPlan.Prepared, b.postgresSQL)
	if e != nil || status != "blocked" {
		return false, errors.New("unreleased lock effect unknown")
	}
	return false, nil
}
