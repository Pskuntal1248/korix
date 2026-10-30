// Package pglock builds fixed controller-owned PostgreSQL lock operations.
// It exposes neither SQL input nor an arbitrary backend-termination primitive.
package pglock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"regexp"
	"strings"
)

type Contract struct{ Run, Table string }
type Holder struct {
	PID     int    `json:"pid"`
	Started string `json:"started"`
	Name    string `json:"name"`
	Granted bool   `json:"granted"`
	Mode    string `json:"mode"`
	Table   string `json:"table"`
}

func (c Contract) Validate(p dataseed.Prepared) error {
	if !dockercli.ValidRunID(c.Run) || !regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`).MatchString(c.Table) {
		return errors.New("fixed run/table lock contract required")
	}
	if e := postgresdata.ValidatePrepared(p); e != nil {
		return e
	}
	for _, t := range p.Fixture.Tables {
		if t.Name == c.Table {
			return nil
		}
	}
	return errors.New("lock table outside declared data")
}
func (c Contract) Name() string { return "korix-lock-" + c.Run }
func (c Contract) HoldSQL(p dataseed.Prepared) (string, error) {
	if e := c.Validate(p); e != nil {
		return "", e
	}
	return fmt.Sprintf(`SET application_name='%s'; BEGIN; SET LOCAL idle_in_transaction_session_timeout='605s'; SET LOCAL statement_timeout='600s'; LOCK TABLE public."%s" IN ACCESS EXCLUSIVE MODE; SELECT pg_sleep(600); ROLLBACK;`, c.Name(), c.Table), nil
}

// Inspect reads only the exact run-owned session holding this declared table.
// Empty/ambiguous/malformed results never become a target or success claim.
func (c Contract) Inspect(ctx context.Context, p dataseed.Prepared, x postgresdata.Exec) (Holder, error) {
	var h Holder
	if e := c.Validate(p); e != nil {
		return h, e
	}
	if x == nil {
		return h, errors.New("fixed executor required")
	}
	sql := fmt.Sprintf(`BEGIN READ ONLY; SET LOCAL statement_timeout='2000ms'; SELECT COALESCE(json_agg(row_to_json(t)),'[]'::json) FROM (SELECT a.pid,a.backend_start::text AS started,a.application_name AS name,l.granted,l.mode,c.relname AS table FROM pg_stat_activity a JOIN pg_locks l ON l.pid=a.pid JOIN pg_class c ON l.relation=c.oid JOIN pg_namespace n ON c.relnamespace=n.oid WHERE a.application_name='%s' AND a.datname=current_database() AND n.nspname='public' AND c.relname='%s' AND l.mode='AccessExclusiveLock' AND l.granted AND a.pid<>pg_backend_pid()) t; COMMIT;`, c.Name(), c.Table)
	out, e := x(ctx, sql)
	var rows []Holder
	if e != nil || len(out) > 4096 || json.Unmarshal([]byte(strings.TrimSpace(out)), &rows) != nil || len(rows) != 1 {
		return h, errors.New("one confirmed lock holder required")
	}
	h = rows[0]
	if h.PID < 1 || h.Started == "" || h.Name != c.Name() || !h.Granted || h.Mode != "AccessExclusiveLock" || h.Table != c.Table {
		return Holder{}, errors.New("lock holder identity invalid")
	}
	return h, nil
}
func (c Contract) Release(ctx context.Context, p dataseed.Prepared, want Holder, x postgresdata.Exec) error {
	now, e := c.Inspect(ctx, p, x)
	if e != nil || now != want {
		return errors.New("confirmed exact holder changed; no termination")
	}
	started := strings.ReplaceAll(now.Started, "'", "''")
	sql := fmt.Sprintf(`BEGIN; SET LOCAL statement_timeout='2000ms'; SELECT pg_terminate_backend(a.pid) FROM pg_stat_activity a WHERE a.pid=%d AND a.backend_start::text='%s' AND a.application_name='%s' AND a.datname=current_database() AND a.pid<>pg_backend_pid(); COMMIT;`, now.PID, started, c.Name())
	out, e := x(ctx, sql)
	if e != nil || strings.TrimSpace(out) != "t" {
		return errors.New("exact holder termination unconfirmed; no retry")
	}
	return nil
}

// Probe distinguishes a specifically confirmed lock timeout from all other SQL
// failures. A missing table, database outage or malformed response is unknown.
func (c Contract) Probe(ctx context.Context, p dataseed.Prepared, x postgresdata.Exec) (string, error) {
	if e := c.Validate(p); e != nil {
		return "", e
	}
	if x == nil {
		return "", errors.New("fixed executor required")
	}
	sql := fmt.Sprintf(`BEGIN READ ONLY; SET LOCAL lock_timeout='100ms'; SET LOCAL statement_timeout='1000ms'; SELECT 'korix_table_readable' FROM (SELECT count(*) FROM public."%s") counted; COMMIT;`, c.Table)
	out, e := x(ctx, sql)
	if e == nil && strings.TrimSpace(out) == "korix_table_readable" {
		return "readable", nil
	}
	if e != nil && strings.Contains(out, "canceling statement due to lock timeout") {
		if _, ie := c.Inspect(ctx, p, x); ie == nil {
			return "blocked", nil
		}
	}
	return "", errors.New("table readability unverified")
}

// Event is private durable action evidence, not a public data-integrity claim.
type Event struct {
	State  string  `json:"state"`
	Holder *Holder `json:"holder,omitempty"`
}
