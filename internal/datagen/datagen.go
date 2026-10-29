// Package datagen turns a discovered schema descriptor into a synthetic-data
// generation PLAN for a per-user Mockaroo key (BYOK). The plan is a proposal:
// it is computed locally, printed for owner review, and never sent anywhere
// by this package. Nothing here holds, reads, or transmits an API key, and
// no schema content leaves the machine - the owner's separate confirmation
// is required before any upload, and this package has no network path at all.
package datagen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Pskuntal1248/korix/internal/schemadisc"
)

const Version = "korix/datagen-plan-v1alpha1"

// Field is one proposed Mockaroo field. Type mappings are grounded in the
// documented Mockaroo Generate API field types; semantic choices (which name
// hint fits) are still inferred, so Certain stays false and the owner
// reviews the plan before anything is generated.
type Field struct {
	Name string `json:"name"`
	Type string `json:"type"` // Mockaroo field type, or "" when fail-closed
	// Params carry type parameters that serialize FLAT on the field object
	// in the documented field-spec body (verified: min/max/decimals in
	// Mockaroo's public API docs example).
	Params  map[string]any `json:"params,omitempty"`
	Certain bool           `json:"certain"`
	Reason  string         `json:"reason"`
	// RefTable records the FK parent a Number range draw binds to; empty
	// for non-FK fields. Lets the loader validate membership against the
	// exact parent key set instead of parsing Reason text.
	RefTable string `json:"ref_table,omitempty"`
}

// TablePlan is one table in dependency order.
type TablePlan struct {
	Table  string  `json:"table"`
	Rows   int     `json:"rows"`
	Fields []Field `json:"fields"`
}

// Precondition is a machine-checkable gate the loader MUST validate before
// inserting generated rows. Requests() emits them with every request set;
// a plan whose constraints are unmodeled carries blockers instead.
type Precondition struct {
	Kind  string `json:"kind"` // empty_target | surrogate_key_confirmed
	Table string `json:"table"`
	Check string `json:"check"` // exact validation the loader performs
}

type Plan struct {
	APIVersion    string         `json:"api_version"`
	Tables        []TablePlan    `json:"tables"` // parents before children (FK order)
	Preconditions []Precondition `json:"preconditions"`
	Issues        []string       `json:"issues,omitempty"`   // resolved deviations (e.g. row clamp)
	Blockers      []string       `json:"blockers,omitempty"` // unresolved: Requests() returns nil
	Limits        []string       `json:"limits"`
}

func limits() []string {
	return []string{
		"a plan is a non-executing proposal: no API call is made, no key is read, and no schema content leaves the machine by this path",
		"inline request bodies still disclose table names, column names and types to Mockaroo at execution time; that disclosure needs the owner's explicit permission and is not reduced by avoiding saved schemas",
		"foreign-key mapping is supported only for a single integer primary key on a fresh empty parent table (Row Number gives ids 1..N); existing rows, natural/text/composite keys, nullable, self or cyclic references fail closed and block the request set",
		"an integer primary key is not proven surrogate by DDL: every generated table carries a surrogate_key_confirmed precondition the owner validates before loading",
		"no loading path exists or has been validated: preconditions are requirements on a future loader, not proof anything enforces them today",
		"discovered UNIQUE, CHECK or unparsed constraint clauses are unmodeled behavior: any table carrying one blocks the whole request set until a human validates the constraint against the mapping",
		"type parameter keys (min/max/decimals) are verified against Mockaroo's public API docs field-spec example; execution must re-verify the full type set against GET /api/types with the owner's key before the first call",
		"generation needs the owner's own Mockaroo key supplied out of band at execution time; the key is never stored or committed and this package never reads it",
		"field-name semantic mappings are inferred (certain:false) and need owner review before generation",
	}
}

// maxRowsPerTable bounds any single table generation request.
const maxRowsPerTable = 1000

// nameHints maps column-name fragments to Mockaroo types. Type-based
// fallbacks apply when no name hint matches.
var nameHints = []struct {
	frag  string
	mtype string
}{
	{"username", "Username"},
	{"email", "Email Address"},
	{"password", "Password"},
	{"first_name", "First Name"},
	{"last_name", "Last Name"},
	{"name", "Full Name"},
	{"title", "Catch Phrase"},
	{"body", "Paragraphs"},
	{"content", "Paragraphs"},
	{"created", "Datetime"},
	{"updated", "Datetime"},
	{"url", "URL"},
	{"city", "City"},
	{"country", "Country"},
}

// integerType reports the SQL types a Row Number surrogate key supports.
func integerType(sqlType string) bool {
	switch strings.ToUpper(strings.Split(strings.TrimSpace(sqlType), "(")[0]) {
	case "INTEGER", "INT", "BIGINT", "SMALLINT", "SERIAL", "BIGSERIAL":
		return true
	}
	return false
}

// mapColumn proposes a Mockaroo type for one column. The only supported
// automatic relationship mapping is: single integer primary key on a fresh
// empty parent (Row Number, ids 1..rows) plus a NOT NULL foreign key to it
// (uniform Number draw over 1..rows; parameter keys per Mockaroo's public
// field-spec example). Every other shape - missing parent, self-reference,
// nullable FK, cyclic FK, non-integer or composite key - fails closed:
// unmapped, with a reason, and BuildPlan adds a blocker so no request set
// is emitted for it.
func mapColumn(c schemadisc.Column, self string, pkCols int, parentPK map[string]bool, cyclic map[string]bool, rows int) Field {
	f := Field{Name: c.Name, Certain: false}
	if c.Primary {
		if pkCols == 1 && integerType(c.Type) {
			f.Type = "Row Number"
			f.Reason = "single integer primary key on a fresh empty table: deterministic row number 1..N"
		} else {
			f.Reason = "primary key is composite or non-integer; no surrogate mapping supported"
		}
		return f
	}
	if c.RefTable != "" {
		switch {
		case c.RefTable == self:
			f.Reason = "self-referencing foreign key: unsupported, no value generated"
		case !parentPK[c.RefTable]:
			f.Reason = fmt.Sprintf("foreign key to %s.%s: parent missing or without a supported single integer primary key, no value generated", c.RefTable, c.RefCol)
		case cyclic[self] || cyclic[c.RefTable]:
			f.Reason = fmt.Sprintf("foreign key to %s.%s is part of a cycle: no deterministic generation order, no value generated", c.RefTable, c.RefCol)
		case c.Nullable:
			f.Reason = fmt.Sprintf("foreign key to %s.%s is nullable: a range draw never yields NULL, no value generated", c.RefTable, c.RefCol)
		default:
			f.Type = "Number"
			f.Params = map[string]any{"min": 1, "max": rows, "decimals": 0}
			f.RefTable = c.RefTable
			f.Reason = fmt.Sprintf("foreign key to %s.%s: uniform draw over the parent's Row Number range 1..%d (same row count, fresh empty parent)", c.RefTable, c.RefCol, rows)
		}
		return f
	}
	lower := strings.ToLower(c.Name)
	for _, h := range nameHints {
		if strings.Contains(lower, h.frag) {
			f.Type = h.mtype
			f.Reason = "column name suggests " + h.mtype
			return f
		}
	}
	switch strings.ToUpper(strings.Split(strings.TrimSpace(c.Type), "(")[0]) {
	case "INTEGER", "INT", "BIGINT", "SMALLINT":
		f.Type = "Number"
		f.Reason = "integer SQL type"
	case "REAL", "FLOAT", "DOUBLE", "NUMERIC", "DECIMAL":
		f.Type = "Number"
		f.Reason = "numeric SQL type"
	case "TEXT", "VARCHAR", "CHAR", "CLOB":
		f.Type = "Sentences"
		f.Reason = "text SQL type without a name hint"
	case "TIMESTAMP", "DATETIME", "DATE":
		f.Type = "Datetime"
		f.Reason = "date/time SQL type"
	case "BOOLEAN", "BOOL":
		f.Type = "Boolean"
		f.Reason = "boolean SQL type"
	default:
		f.Reason = "unsupported SQL type " + c.Type + "; no mapping proposed"
	}
	return f
}

// orderTables returns table names with parents before children, plus the
// set of tables caught in a dependency cycle (or referencing a missing
// parent). Cyclic tables are listed last for display; their relationships
// fail closed in the plan and block the request set.
func orderTables(d schemadisc.Descriptor, issues *[]string) ([]string, map[string]bool) {
	deps := map[string]map[string]bool{}
	cyclic := map[string]bool{}
	names := []string{}
	for _, t := range d.Tables {
		names = append(names, t.Name)
		deps[t.Name] = map[string]bool{}
		for _, c := range t.Columns {
			if c.RefTable != "" && c.RefTable != t.Name {
				deps[t.Name][c.RefTable] = true
			}
		}
	}
	var out []string
	done := map[string]bool{}
	for len(out) < len(names) {
		progress := false
		for _, n := range names {
			if done[n] {
				continue
			}
			ready := true
			for dep := range deps[n] {
				if !done[dep] {
					ready = false
					break
				}
			}
			if ready {
				out = append(out, n)
				done[n] = true
				progress = true
			}
		}
		if !progress {
			var stuck []string
			for _, n := range names {
				if !done[n] {
					stuck = append(stuck, n)
					cyclic[n] = true
				}
			}
			sort.Strings(stuck)
			out = append(out, stuck...)
			for _, s := range stuck {
				done[s] = true
			}
		}
	}
	return out, cyclic
}

// BuildPlan maps a descriptor into an ordered, bounded generation plan.
// rows is clamped to maxRowsPerTable; zero or negative becomes the default
// small sample.
func BuildPlan(d schemadisc.Descriptor, rows int) Plan {
	if rows <= 0 {
		rows = 25
	}
	p := Plan{APIVersion: Version, Limits: limits()}
	if rows > maxRowsPerTable {
		p.Issues = append(p.Issues, fmt.Sprintf("requested %d rows clamped to %d per table", rows, maxRowsPerTable))
		rows = maxRowsPerTable
	}
	byName := map[string]schemadisc.Table{}
	parentPK := map[string]bool{}
	pkCols := map[string]int{}
	for _, t := range d.Tables {
		byName[t.Name] = t
		for _, c := range t.Columns {
			if c.Primary {
				pkCols[t.Name]++
				if integerType(c.Type) {
					parentPK[t.Name] = true
				}
			}
		}
		if pkCols[t.Name] != 1 {
			parentPK[t.Name] = false
		}
	}
	order, cyclic := orderTables(d, &p.Issues)
	if len(cyclic) > 0 {
		names := []string{}
		for n := range cyclic {
			names = append(names, n)
		}
		sort.Strings(names)
		p.Blockers = append(p.Blockers, "foreign-key cycle or missing parent among: "+strings.Join(names, ", "))
	}
	for _, name := range order {
		tp := TablePlan{Table: name, Rows: rows}
		if cs := byName[name].Constraints; len(cs) > 0 {
			p.Blockers = append(p.Blockers, fmt.Sprintf("%s: unmodeled constraint(s) [%s]; automatic loading blocked until a human validates them against the mapping", name, strings.Join(cs, "; ")))
		}
		// Requirements, not enforcement: no loading path exists yet. These
		// preconditions bind whatever loader is built later; until one
		// exists and validates them before mutating anything, there is no
		// verified automatic datagen outcome at all.
		p.Preconditions = append(p.Preconditions,
			Precondition{Kind: "empty_target", Table: name, Check: "SELECT COUNT(*) FROM " + name + " must return 0 before any generated row is inserted"},
			Precondition{Kind: "surrogate_key_confirmed", Table: name, Check: "owner confirms the integer primary key of " + name + " is a surrogate key with no business meaning; DDL cannot prove this"})
		for _, c := range byName[name].Columns {
			f := mapColumn(c, name, pkCols[name], parentPK, cyclic, rows)
			if f.Type == "" {
				p.Blockers = append(p.Blockers, fmt.Sprintf("%s.%s unmapped: %s", name, c.Name, f.Reason))
			}
			tp.Fields = append(tp.Fields, f)
		}
		p.Tables = append(p.Tables, tp)
	}
	return p
}

// Request is one documented Mockaroo Generate API call shape. It is plan
// data only; nothing executes it here. Fields are inline in the request
// body, so no saved schema is ever uploaded.
type Request struct {
	Method        string         `json:"method"`
	URL           string         `json:"url"`
	Table         string         `json:"table"`
	Count         int            `json:"count"`
	Fields        []Field        `json:"fields"`
	Preconditions []Precondition `json:"preconditions"` // loader must validate all before insert
}

// Requests renders the plan as documented POST /api/generate.sql calls, one
// per table in dependency order. It returns nil while any blocker or
// unmapped field is unresolved: a partial or invalid request set is never
// emitted as generation-ready. The API key is a query/header value the
// owner supplies at execution time; it appears nowhere in the plan.
func (p Plan) Requests() []Request {
	if len(p.Blockers) > 0 {
		return nil
	}
	byTable := map[string][]Precondition{}
	for _, pc := range p.Preconditions {
		byTable[pc.Table] = append(byTable[pc.Table], pc)
	}
	var out []Request
	for _, t := range p.Tables {
		out = append(out, Request{
			Method:        "POST",
			URL:           "https://api.mockaroo.com/api/generate.sql",
			Table:         t.Table,
			Count:         t.Rows,
			Fields:        t.Fields,
			Preconditions: byTable[t.Table],
		})
	}
	return out
}
