// Package postgresdata is a bounded controller-owned SQL adapter for reviewed
// synthetic fixtures. It does not choose a server, connection, role or SQL tool.
package postgresdata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"strings"
)

type Exec func(context.Context, string) (string, error)
type Report struct {
	Verified      bool `json:"verified"`
	Passed        bool `json:"passed"`
	TablesChecked int  `json:"tables_checked"`
}

func ValidatePrepared(p dataseed.Prepared) error { return checked(p) }
func checked(p dataseed.Prepared) error {
	b, e := json.Marshal(p.Fixture)
	if e != nil {
		return e
	}
	v, e := dataseed.Parse(bytes.NewReader(b))
	if e != nil || v.SHA256 != p.SHA256 || v.Rows != p.Rows {
		return errors.New("reviewed declarative fixture required")
	}
	for _, t := range p.Fixture.Tables {
		for _, row := range t.Rows {
			for _, cell := range row {
				var text string
				if json.Unmarshal(cell, &text) == nil && strings.ContainsRune(text, 0) {
					return errors.New("PostgreSQL text cannot contain NUL")
				}
			}
		}
		for _, c := range t.Columns {
			if c.Type == "REAL" {
				return errors.New("initial PostgreSQL adapter supports INTEGER/TEXT only")
			}
		}
	}
	return dataseed.ValidateVerificationPolicy("preserve-original", p)
}
func ident(s string) string { return `"` + s + `"` }
func literal(v json.RawMessage) string {
	if string(v) == "null" {
		return "NULL"
	}
	var text string
	if json.Unmarshal(v, &text) == nil {
		return "'" + strings.ReplaceAll(text, "'", "''") + "'"
	}
	return string(v)
}

// Seed refuses any existing user table, then creates/inserts in one transaction.
// Error leaves no partial transaction; callers still independently verify rows.
func Seed(ctx context.Context, p dataseed.Prepared, x Exec) error {
	if x == nil {
		return errors.New("fixed database executor required")
	}
	if e := checked(p); e != nil {
		return e
	}
	var sql strings.Builder
	sql.WriteString("BEGIN; SET LOCAL statement_timeout='3000ms'; SET LOCAL standard_conforming_strings=on; DO $$ BEGIN IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema='public') THEN RAISE EXCEPTION 'fresh public schema required'; END IF; END $$;\n")
	for _, t := range p.Fixture.Tables {
		cols := []string{}
		keys := []string{}
		for _, c := range t.Columns {
			typ := map[string]string{"INTEGER": "BIGINT", "REAL": "DOUBLE PRECISION", "TEXT": "TEXT"}[c.Type]
			cols = append(cols, ident(c.Name)+" "+typ)
			if c.PrimaryKey {
				keys = append(keys, ident(c.Name))
			}
		}
		cols = append(cols, "PRIMARY KEY ("+strings.Join(keys, ",")+")")
		fmt.Fprintf(&sql, "CREATE TABLE public.%s (%s);\n", ident(t.Name), strings.Join(cols, ","))
		for _, row := range t.Rows {
			vs := []string{}
			for _, v := range row {
				vs = append(vs, literal(v))
			}
			fmt.Fprintf(&sql, "INSERT INTO public.%s VALUES (%s);\n", ident(t.Name), strings.Join(vs, ","))
		}
	}
	sql.WriteString("COMMIT;")
	_, e := x(ctx, sql.String())
	return e
}

// Verify uses a read-only transaction and direct schema/row reads, never HTTP.
// It checks declared column order/types/primary keys plus exact or retained rows.
func Verify(ctx context.Context, p dataseed.Prepared, policy string, x Exec) (Report, error) {
	r := Report{}
	if x == nil {
		return r, errors.New("fixed database executor required")
	}
	if e := checked(p); e != nil {
		return r, e
	}
	if policy != "exact" && policy != "preserve-original" {
		return r, errors.New("explicit verification policy required")
	}
	var sql strings.Builder
	sql.WriteString("BEGIN READ ONLY; SET LOCAL statement_timeout='3000ms'; SET LOCAL standard_conforming_strings=on;\n")
	for _, t := range p.Fixture.Tables {
		fmt.Fprintf(&sql, `SELECT json_build_object('table',%s,'columns',(SELECT json_agg(json_build_array(column_name,data_type,is_nullable) ORDER BY ordinal_position) FROM information_schema.columns WHERE table_schema='public' AND table_name=%s),'keys',(SELECT COALESCE(json_agg(a.attname ORDER BY k.ord),'[]'::json) FROM pg_index i CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY k(num,ord) JOIN pg_attribute a ON a.attrelid=i.indrelid AND a.attnum=k.num WHERE i.indrelid='public.%s'::regclass AND i.indisprimary),'rows',(SELECT COALESCE(json_agg(v),'[]'::json) FROM (SELECT json_build_array(`, literal(json.RawMessage(fmt.Sprintf("%q", t.Name))), literal(json.RawMessage(fmt.Sprintf("%q", t.Name))), ident(t.Name))
		cols := []string{}
		for _, c := range t.Columns {
			cols = append(cols, ident(c.Name))
		}
		fmt.Fprintf(&sql, "%s) v FROM public.%s LIMIT 1001) bounded));\n", strings.Join(cols, ","), ident(t.Name))
	}
	sql.WriteString("COMMIT;")
	out, e := x(ctx, sql.String())
	if e != nil || len(out) > 2<<20 {
		return r, errors.New("direct PostgreSQL evidence unavailable")
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != len(p.Fixture.Tables) {
		return r, errors.New("PostgreSQL evidence row count invalid")
	}
	r.Verified = true
	r.Passed = true
	for i, t := range p.Fixture.Tables {
		var v struct {
			Table   string              `json:"table"`
			Columns [][]string          `json:"columns"`
			Keys    []string            `json:"keys"`
			Rows    [][]json.RawMessage `json:"rows"`
		}
		if json.Unmarshal([]byte(lines[i]), &v) != nil || v.Table != t.Name || len(v.Rows) > 1000 {
			return Report{}, errors.New("invalid PostgreSQL evidence")
		}
		r.TablesChecked++
		if len(v.Columns) != len(t.Columns) {
			r.Passed = false
			continue
		}
		keys := []string{}
		for j, c := range t.Columns {
			typ := map[string]string{"INTEGER": "bigint", "REAL": "double precision", "TEXT": "text"}[c.Type]
			nullable := "YES"
			if c.PrimaryKey {
				nullable = "NO"
				keys = append(keys, c.Name)
			}
			if len(v.Columns[j]) != 3 || v.Columns[j][0] != c.Name || v.Columns[j][1] != typ || v.Columns[j][2] != nullable {
				r.Passed = false
			}
		}
		a, _ := json.Marshal(keys)
		b, _ := json.Marshal(v.Keys)
		if !bytes.Equal(a, b) {
			r.Passed = false
		}
		want := map[string]int{}
		for _, row := range t.Rows {
			raw, _ := json.Marshal(row)
			want[string(raw)]++
		}
		actual := map[string]int{}
		for _, row := range v.Rows {
			raw, _ := json.Marshal(row)
			actual[string(raw)]++
		}
		for k, n := range want {
			if actual[k] != n {
				r.Passed = false
			}
		}
		if policy == "exact" && len(v.Rows) != len(t.Rows) {
			r.Passed = false
		}
	}
	return r, nil
}

// ServerState is observed directly from PostgreSQL, not application health.
// Local cluster identity/settings are not replica membership or power-loss proof.
type ServerState struct {
	SystemIdentifier  string `json:"system_identifier"`
	Database          string `json:"database"`
	Writable          bool   `json:"writable"`
	FSync             bool   `json:"fsync"`
	FullPageWrites    bool   `json:"full_page_writes"`
	SynchronousCommit string `json:"synchronous_commit"`
}

func InspectServer(ctx context.Context, x Exec) (ServerState, error) {
	var state ServerState
	if x == nil {
		return state, errors.New("fixed database executor required")
	}
	out, e := x(ctx, `BEGIN READ ONLY; SET LOCAL statement_timeout='3000ms'; SELECT json_build_object('system_identifier',(SELECT system_identifier::text FROM pg_control_system()),'database',current_database(),'writable',NOT pg_is_in_recovery(),'fsync',current_setting('fsync')='on','full_page_writes',current_setting('full_page_writes')='on','synchronous_commit',current_setting('synchronous_commit')); COMMIT;`)
	if e != nil || len(out) > 4096 || json.Unmarshal([]byte(strings.TrimSpace(out)), &state) != nil || state.SystemIdentifier == "" || state.Database != "postgres" {
		return ServerState{}, errors.New("PostgreSQL server identity unavailable")
	}
	for _, c := range state.SystemIdentifier {
		if c < '0' || c > '9' {
			return ServerState{}, errors.New("invalid PostgreSQL system identity")
		}
	}
	if !state.Writable || !state.FSync || !state.FullPageWrites || state.SynchronousCommit != "on" {
		return state, errors.New("required local PostgreSQL durability settings changed")
	}
	return state, nil
}
