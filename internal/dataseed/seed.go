// Package dataseed prepares a deliberately narrow declarative SQLite fixture.
// No SQL, shell or arbitrary local path comes from the fixture.
package dataseed

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"strings"
)

const Version = "korix/sqlite-fixture-v1alpha1"

type Fixture struct {
	APIVersion string  `json:"api_version"`
	Tables     []Table `json:"tables"`
}
type Table struct {
	Name    string              `json:"name"`
	Columns []Column            `json:"columns"`
	Rows    [][]json.RawMessage `json:"rows"`
}
type Column struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	PrimaryKey bool   `json:"primary_key"`
}
type Prepared struct {
	Fixture Fixture
	SHA256  string
	Rows    int
}

var id = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func Parse(r io.Reader) (Prepared, error) {
	var p Prepared
	b, e := io.ReadAll(io.LimitReader(r, 1<<20+1))
	if e != nil || len(b) > 1<<20 {
		return p, errors.New("fixture exceeds1MiB or unreadable")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&p.Fixture); e != nil {
		return p, e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return p, errors.New("one fixture document required")
	}
	f := p.Fixture
	if f.APIVersion != Version || len(f.Tables) < 1 || len(f.Tables) > 8 {
		return p, errors.New("fixture version or table count unsupported")
	}
	tables := map[string]bool{}
	for _, t := range f.Tables {
		if !id.MatchString(t.Name) || strings.HasPrefix(t.Name, "sqlite_") || tables[t.Name] || len(t.Columns) < 1 || len(t.Columns) > 32 {
			return p, errors.New("invalid table/column count")
		}
		tables[t.Name] = true
		cols := map[string]bool{}
		pk := 0
		for _, c := range t.Columns {
			if !id.MatchString(c.Name) || strings.HasPrefix(c.Name, "sqlite_") || cols[c.Name] || (c.Type != "TEXT" && c.Type != "INTEGER" && c.Type != "REAL") {
				return p, errors.New("invalid column name/type")
			}
			cols[c.Name] = true
			if c.PrimaryKey {
				pk++
			}
		}
		if pk > 4 {
			return p, errors.New("at most four primary-key columns per table")
		}
		for _, row := range t.Rows {
			p.Rows++
			if p.Rows > 1000 || len(row) != len(t.Columns) {
				return p, errors.New("row count/width invalid")
			}
			for i, v := range row {
				if len(v) > 8192 {
					return p, errors.New("cell exceeds8KiB")
				}
				if string(v) == "null" {
					if t.Columns[i].PrimaryKey {
						return p, errors.New("primary key cannot be null")
					}
					continue
				}
				var s string
				var n json.Number
				switch t.Columns[i].Type {
				case "TEXT":
					if json.Unmarshal(v, &s) != nil {
						return p, errors.New("TEXT cell must be string/null")
					}
				case "INTEGER", "REAL":
					dec := json.NewDecoder(bytes.NewReader(v))
					dec.UseNumber()
					var x any
					if dec.Decode(&x) != nil {
						return p, errors.New("numeric cell invalid")
					}
					var ok bool
					n, ok = x.(json.Number)
					if !ok {
						return p, errors.New("numeric cell must be number/null")
					}
					if t.Columns[i].Type == "INTEGER" {
						if _, e = n.Int64(); e != nil {
							return p, errors.New("INTEGER cell out of int64 range")
						}
					} else if value, err := n.Float64(); err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
						return p, errors.New("REAL cell invalid")
					}
				}
			}
		}
	}
	canonical, e := json.Marshal(f)
	if e != nil {
		return p, e
	}
	h := sha256.Sum256(canonical)
	p.SHA256 = hex.EncodeToString(h[:])
	return p, nil
}
