// Package schemadisc turns discovered schema/migration TEXT into a bounded
// schema descriptor: tables, columns, keys and foreign-key relationships.
// It reads SQL DDL and declarative migration files only. It never opens
// database binaries (sqlite .db files are evidence of existence, not parsed
// here), never connects to a live database, and never reads credentials.
// The descriptor is what synthetic-data generation and data hints consume;
// it is not proof the schema applies or is current - that is established by
// loading it against the real database during onboarding.
package schemadisc

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const Version = "korix/schema-descriptor-v1alpha1"

type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Primary  bool   `json:"primary,omitempty"`
	Nullable bool   `json:"nullable"`
	RefTable string `json:"ref_table,omitempty"`
	RefCol   string `json:"ref_col,omitempty"`
}

type Table struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
	// Constraints records UNIQUE/CHECK/CONSTRAINT clauses and any body part
	// the bounded parser did not recognize, as normalized text. Skipped DDL
	// is surfaced here, never silently dropped; consumers that generate or
	// load data must treat any entry as unmodeled behavior.
	Constraints []string `json:"constraints,omitempty"`
	Source      string   `json:"source"` // file the DDL was read from
}

type Descriptor struct {
	APIVersion string   `json:"api_version"`
	Tables     []Table  `json:"tables"`
	Issues     []string `json:"issues,omitempty"`
	Limits     []string `json:"limits"`
}

func limits() []string {
	return []string{
		"descriptor parsed from DDL text only; database binaries are never opened and live databases never connected",
		"parsing is a bounded subset of SQL DDL; unsupported statements are reported as issues, not guessed",
		"a parsed schema is not proof it applies to the app or is current; loading against the real database establishes that",
		"constraints declared outside CREATE TABLE bodies (CREATE UNIQUE INDEX, ALTER TABLE ADD CONSTRAINT, triggers) are not visible here; their absence from a descriptor proves nothing",
	}
}

var (
	reCreateTable = regexp.MustCompile(`(?is)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?["` + "`" + `\[]?([A-Za-z_][A-Za-z0-9_]*)["` + "`" + `\]]?\s*\((.*?)\)\s*;`)
	reReferences  = regexp.MustCompile(`(?i)REFERENCES\s+["` + "`" + `\[]?([A-Za-z_][A-Za-z0-9_]*)["` + "`" + `\]]?\s*\(\s*["` + "`" + `\[]?([A-Za-z_][A-Za-z0-9_]*)`)
	reIdent       = regexp.MustCompile(`^["` + "`" + `\[]?([A-Za-z_][A-Za-z0-9_]*)["` + "`" + `\]]?\s+(.+)$`)
)

// maxDDLBytes bounds one DDL source; larger files are truncated with an
// issue rather than read without limit.
const maxDDLBytes = 1 << 20

// clip bounds recorded constraint text.
func clip(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 120 {
		return s[:120] + "..."
	}
	return s
}

// Parse builds the descriptor from named DDL texts (path -> content).
// Unknown or unparseable statements are listed as issues. Results are
// deterministic regardless of input order.
func Parse(files map[string]string) Descriptor {
	d := Descriptor{APIVersion: Version, Limits: limits()}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		content := files[name]
		if len(content) > maxDDLBytes {
			content = content[:maxDDLBytes]
			d.Issues = append(d.Issues, fmt.Sprintf("%s: DDL truncated at %d bytes", name, maxDDLBytes))
		}
		matches := reCreateTable.FindAllStringSubmatchIndex(content, -1)
		if len(matches) == 0 {
			d.Issues = append(d.Issues, name+": no CREATE TABLE statements recognized")
			continue
		}
		for _, m := range matches {
			t := Table{Name: content[m[2]:m[3]], Source: name}
			body := content[m[4]:m[5]]
			t.Columns, t.Constraints = parseColumns(body)
			if len(t.Columns) == 0 {
				d.Issues = append(d.Issues, fmt.Sprintf("%s: table %s has no parsed columns", name, t.Name))
				continue
			}
			d.Tables = append(d.Tables, t)
		}
	}
	sort.Slice(d.Tables, func(i, j int) bool { return d.Tables[i].Name < d.Tables[j].Name })
	return d
}

// parseColumns handles the common DDL shapes: typed columns with optional
// PRIMARY KEY / NOT NULL / REFERENCES, plus table-level PRIMARY KEY and
// FOREIGN KEY constraints. UNIQUE/CHECK/CONSTRAINT clauses and anything
// unrecognized are returned as constraint text, not dropped.
func parseColumns(body string) ([]Column, []string) {
	var cols []Column
	var constraints []string
	byName := map[string]int{}
	for _, part := range splitTopLevel(body) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		upper := strings.ToUpper(part)
		if strings.HasPrefix(upper, "PRIMARY KEY") {
			inner := betweenParens(part)
			for _, n := range strings.Split(inner, ",") {
				name := strings.Trim(strings.TrimSpace(n), "\"`[]")
				if i, ok := byName[name]; ok {
					cols[i].Primary = true
					cols[i].Nullable = false
				}
			}
			continue
		}
		if strings.HasPrefix(upper, "FOREIGN KEY") {
			inner := firstParens(part)
			if m := reReferences.FindStringSubmatch(part); m != nil {
				local := strings.Trim(strings.TrimSpace(strings.Split(inner, ",")[0]), "\"`[]")
				if i, ok := byName[local]; ok {
					cols[i].RefTable, cols[i].RefCol = m[1], m[2]
				}
			}
			continue
		}
		if strings.HasPrefix(upper, "UNIQUE") || strings.HasPrefix(upper, "CHECK") || strings.HasPrefix(upper, "CONSTRAINT") || strings.HasPrefix(upper, "EXCLUDE") || strings.HasPrefix(upper, "LIKE ") {
			constraints = append(constraints, clip(part))
			continue
		}
		if strings.HasPrefix(upper, "INDEX") || strings.HasPrefix(upper, "KEY ") {
			// In-body INDEX/KEY are non-unique by syntax (UNIQUE INDEX /
			// UNIQUE KEY start with UNIQUE and are captured above), so they
			// constrain nothing. Unique indexes declared OUTSIDE the table
			// body (CREATE UNIQUE INDEX) are invisible to this parser - see
			// the descriptor limits.
			continue
		}
		m := reIdent.FindStringSubmatch(part)
		if m == nil {
			constraints = append(constraints, "unparsed: "+clip(part))
			continue
		}
		c := Column{Name: m[1], Nullable: true}
		rest := m[2]
		fields := strings.Fields(rest)
		if len(fields) > 0 {
			c.Type = strings.TrimRight(fields[0], ",")
		}
		u := strings.ToUpper(rest)
		if strings.Contains(u, "PRIMARY KEY") {
			c.Primary, c.Nullable = true, false
		}
		if strings.Contains(u, "UNIQUE") {
			constraints = append(constraints, "UNIQUE("+c.Name+")")
		}
		if strings.Contains(u, "CHECK") {
			constraints = append(constraints, "CHECK on "+c.Name+": "+clip(rest))
		}
		if strings.Contains(u, "NOT NULL") {
			c.Nullable = false
		}
		if rm := reReferences.FindStringSubmatch(rest); rm != nil {
			c.RefTable, c.RefCol = rm[1], rm[2]
		}
		byName[c.Name] = len(cols)
		cols = append(cols, c)
	}
	return cols, constraints
}

// splitTopLevel splits a table body on commas that are not inside
// parentheses, so CHECK(a, b) and DECIMAL(10,2) stay intact.
func splitTopLevel(body string) []string {
	var out []string
	depth := 0
	start := 0
	for i, r := range body {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, body[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, body[start:])
	return out
}

// firstParens returns the FIRST parenthesized group (used for FOREIGN KEY
// local column lists, where the REFERENCES target has its own group).
func firstParens(s string) string {
	i := strings.Index(s, "(")
	if i < 0 {
		return ""
	}
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[i+1 : j]
			}
		}
	}
	return ""
}

func betweenParens(s string) string {
	i := strings.Index(s, "(")
	j := strings.LastIndex(s, ")")
	if i < 0 || j <= i {
		return ""
	}
	return s[i+1 : j]
}

// ForeignKeys lists (table.column -> reftable.refcol) edges, the input
// synthetic-data generators need for relationship-preserving rows.
func (d Descriptor) ForeignKeys() [][2]string {
	var out [][2]string
	for _, t := range d.Tables {
		for _, c := range t.Columns {
			if c.RefTable != "" {
				out = append(out, [2]string{t.Name + "." + c.Name, c.RefTable + "." + c.RefCol})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}
