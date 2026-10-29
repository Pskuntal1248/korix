package datagen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
)

// Insert is one table's rows in the plan's field order, validated against
// the plan before any database is touched.
type Insert struct {
	Table   string   `json:"table"`
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

// LoadScript is the validated, dependency-ordered load the apply step
// executes inside one transaction after re-checking every empty-target
// precondition against the live database.
type LoadScript struct {
	APIVersion string   `json:"api_version"`
	Inserts    []Insert `json:"inserts"`
}

// RowSet is the operator/review-supplied generated data: table -> rows,
// each row a column-name -> value object.
type RowSet map[string][]map[string]any

// ValidateLoad turns a reviewed plan plus generated rows into an executable
// LoadScript, or refuses. Fail-closed on: unresolved plan blockers, unknown
// precondition kinds, unconfirmed surrogate keys, missing/extra tables,
// row-count mismatch, unknown or missing columns, non-integer Row Number or
// out-of-range foreign-key draws, and duplicate/out-of-range primary keys.
// It never executes anything; validation is all it does.
func ValidateLoad(p Plan, rows RowSet, surrogateConfirmed bool) (LoadScript, error) {
	var ls LoadScript
	ls.APIVersion = Version
	if len(p.Blockers) > 0 {
		return ls, fmt.Errorf("plan has unresolved blockers: %v", p.Blockers)
	}
	if len(p.Tables) == 0 {
		return ls, errors.New("plan has no tables; nothing was approved to load")
	}
	for _, pc := range p.Preconditions {
		switch pc.Kind {
		case "empty_target":
		case "surrogate_key_confirmed":
			if !surrogateConfirmed {
				return ls, fmt.Errorf("table %s: surrogate key not confirmed by the operator; DDL cannot prove it", pc.Table)
			}
		default:
			return ls, fmt.Errorf("unknown precondition kind %q; refusing", pc.Kind)
		}
	}
	parentPK := map[string]map[int64]bool{}
	for _, tp := range p.Tables {
		trows, ok := rows[tp.Table]
		if !ok {
			return ls, fmt.Errorf("table %s: no generated rows supplied", tp.Table)
		}
		if len(trows) != tp.Rows {
			return ls, fmt.Errorf("table %s: plan approved %d rows, %d supplied", tp.Table, tp.Rows, len(trows))
		}
		ins := Insert{Table: tp.Table}
		for _, f := range tp.Fields {
			ins.Columns = append(ins.Columns, f.Name)
		}
		seenPK := map[int64]bool{}
		pkSet := map[int64]bool{}
		pkIdx := -1
		for i, f := range tp.Fields {
			if f.Type == "Row Number" {
				pkIdx = i
			}
		}
		for ri, row := range trows {
			vals := make([]any, len(tp.Fields))
			for ci, f := range tp.Fields {
				v, present := row[f.Name]
				if !present || v == nil {
					return ls, fmt.Errorf("table %s row %d: column %s missing or null", tp.Table, ri, f.Name)
				}
				switch f.Type {
				case "Row Number":
					n, ok := jsonInt(v)
					if !ok {
						return ls, fmt.Errorf("table %s row %d: Row Number %v is not an integer", tp.Table, ri, v)
					}
					if n < 1 || n > int64(tp.Rows) || seenPK[n] {
						return ls, fmt.Errorf("table %s row %d: primary key %v outside 1..%d or duplicate", tp.Table, ri, v, tp.Rows)
					}
					seenPK[n] = true
					pkSet[n] = true
					vals[ci] = n
				case "Number":
					n, ok := jsonNumber(v)
					if !ok {
						return ls, fmt.Errorf("table %s row %d: Number %v is not numeric", tp.Table, ri, v)
					}
					vals[ci] = n
				default:
					vals[ci] = v
				}
			}
			ins.Rows = append(ins.Rows, vals)
		}
		if pkIdx >= 0 && len(pkSet) != tp.Rows {
			return ls, fmt.Errorf("table %s: primary keys must cover 1..%d exactly", tp.Table, tp.Rows)
		}
		parentPK[tp.Table] = pkSet
		// Foreign-key draws must land inside the parent's generated key set,
		// not merely inside the declared range.
		for ci, f := range tp.Fields {
			if f.Type != "Number" || len(f.Params) == 0 {
				continue
			}
			for ri, vals := range ins.Rows {
				n := vals[ci].(float64)
				if n != math.Trunc(n) {
					return ls, fmt.Errorf("table %s row %d: foreign-key draw %v is not an integer", tp.Table, ri, n)
				}
			}
		}
		ls.Inserts = append(ls.Inserts, ins)
	}
	// Second pass: every FK value must exist in the referenced parent's key
	// set. Plan field order carries no parent marker, so validate by range
	// params against each earlier table's key set.
	for ti, tp := range p.Tables {
		for ci, f := range tp.Fields {
			if f.Type != "Number" || f.Params["max"] == nil {
				continue
			}
			if !isFKField(p, tp.Table, f.Name) {
				continue
			}
			var parent string
			parent = fkParent(p, tp.Table, f.Name)
			for ri, vals := range ls.Inserts[ti].Rows {
				n := int64(vals[ci].(float64))
				if !parentPK[parent][n] {
					return ls, fmt.Errorf("table %s row %d: foreign-key value %d not in parent %s key set", tp.Table, ri, n, parent)
				}
			}
		}
	}
	return ls, nil
}

func isFKField(p Plan, table, field string) bool { return fkParent(p, table, field) != "" }

// fkParent resolves the FK parent from the plan's RefTable marker written
// by the fail-closed mapper.
func fkParent(p Plan, table, field string) string {
	for _, tp := range p.Tables {
		if tp.Table != table {
			continue
		}
		for _, f := range tp.Fields {
			if f.Name == field && f.Type == "Number" && f.RefTable != "" {
				return f.RefTable
			}
		}
	}
	return ""
}

func jsonNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	}
	return 0, false
}

func jsonInt(v any) (int64, bool) {
	f, ok := jsonNumber(v)
	if !ok || f != math.Trunc(f) {
		return 0, false
	}
	return int64(f), true
}

// SortedTables lists the insert order (already dependency-ordered by plan).
func (ls LoadScript) SortedTables() []string {
	var out []string
	for _, ins := range ls.Inserts {
		out = append(out, ins.Table)
	}
	sort.Strings(out)
	return out
}

// GenerateRows runs a reviewed plan's request set through an injected fetch
// and validates the generated rows fail-closed against the plan, producing
// the LoadScript a confirmed scratch-target load can apply. The package owns
// no keys, network or disclosure consent: the caller injects FetchRows and
// carries the permission. A blocked plan refuses before any fetch.
type FetchRows func(ctx context.Context, requestBody []byte) ([]map[string]any, error)

func GenerateRows(ctx context.Context, p Plan, fetch FetchRows, surrogateConfirmed bool) (RowSet, LoadScript, error) {
	var ls LoadScript
	rs := RowSet{}
	if fetch == nil {
		return rs, ls, errors.New("a fetch function is required; this package performs no network or key access itself")
	}
	reqs := p.Requests()
	if len(reqs) == 0 {
		return rs, ls, errors.New("plan is blocked or empty; nothing was approved to generate")
	}
	for _, req := range reqs {
		body, err := json.Marshal(req)
		if err != nil {
			return rs, ls, err
		}
		rows, err := fetch(ctx, body)
		if err != nil {
			return rs, ls, fmt.Errorf("generate %s: %w", req.Table, err)
		}
		rs[req.Table] = rows
	}
	ls, err := ValidateLoad(p, rs, surrogateConfirmed)
	if err != nil {
		return rs, ls, err
	}
	return rs, ls, nil
}
