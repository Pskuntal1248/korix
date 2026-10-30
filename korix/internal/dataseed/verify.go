package dataseed

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
)

//go:embed verify.py
var VerifyScript string

type FaultScope struct {
	Verified              bool `json:"verified"`
	Passed                bool `json:"passed"`
	TablesChecked         int  `json:"tables_checked"`
	TemporarilyUnobserved int  `json:"temporarily_unobserved"`
}
type Verification struct {
	FaultScope            *FaultScope `json:"fault_scope,omitempty"`
	TemporarilyUnobserved int         `json:"temporarily_unobserved,omitempty"`
	Reason                string      `json:"reason,omitempty"`
	Policy                string      `json:"policy"`
	Verified              bool        `json:"verified"`
	Passed                bool        `json:"passed"`
	TablesChecked         int         `json:"tables_checked"`
	FixtureSHA256         string      `json:"fixture_sha256"`
}

func Verify(ctx context.Context, t Target, p Prepared, exec Exec) (Verification, error) {
	return VerifyPolicy(ctx, t, p, "exact", exec)
}

func ValidateVerificationPolicy(policy string, p Prepared) error {
	if policy == "" || policy == "exact" {
		return nil
	}
	if policy != "preserve-original" {
		return errors.New("unsupported data verification policy")
	}
	for _, table := range p.Fixture.Tables {
		indices := []int{}
		seen := map[string]bool{}
		for i, c := range table.Columns {
			if c.PrimaryKey {
				indices = append(indices, i)
				if c.Type == "REAL" {
					return errors.New("preserved identity must be TEXT or INTEGER")
				}
			}
		}
		if len(indices) < 1 || len(indices) > 4 {
			return errors.New("preserve-original needs one to four primary-key columns")
		}
		for _, row := range table.Rows {
			identity := []any{}
			for _, i := range indices {
				if table.Columns[i].Type == "INTEGER" {
					var n int64
					if string(row[i]) == "null" || json.Unmarshal(row[i], &n) != nil {
						return errors.New("invalid preserved identity")
					}
					identity = append(identity, n)
				} else {
					var text string
					if string(row[i]) == "null" || json.Unmarshal(row[i], &text) != nil {
						return errors.New("invalid preserved identity")
					}
					identity = append(identity, text)
				}
			}
			encoded, _ := json.Marshal(identity)
			key := string(encoded)
			if seen[key] {
				return errors.New("duplicate preserved identity")
			}
			seen[key] = true
		}
	}
	return nil
}

func VerifyPolicy(ctx context.Context, t Target, p Prepared, policy string, exec Exec) (Verification, error) {
	return verifyPolicy(ctx, t, p, policy, "", exec)
}

// VerifyAbsentTable permits only a confirmed controller-injected absent table;
// every other declared table still uses the original independent oracle.
func VerifyAbsentTable(ctx context.Context, t Target, p Prepared, policy, table string, exec Exec) (Verification, error) {
	found := false
	for _, one := range p.Fixture.Tables {
		found = found || one.Name == table
	}
	if !found {
		return Verification{}, errors.New("absent table outside declared fixture")
	}
	return verifyPolicy(ctx, t, p, policy, table, exec)
}
func verifyPolicy(ctx context.Context, t Target, p Prepared, policy, absent string, exec Exec) (Verification, error) {
	if policy == "" {
		policy = "exact"
	}
	v := Verification{FixtureSHA256: p.SHA256, Policy: policy}
	if e := ValidateVerificationPolicy(policy, p); e != nil {
		return v, e
	}
	if e := t.Validate(); e != nil {
		return v, e
	}
	if exec == nil {
		return v, errors.New("verification executor required")
	}
	b, e := json.Marshal(p.Fixture)
	if e != nil {
		return v, e
	}
	checked, e := Parse(bytes.NewReader(b))
	if e != nil || checked.SHA256 != p.SHA256 || checked.Rows != p.Rows {
		return v, errors.New("verification fixture changed")
	}
	out, e := exec(ctx, "python3", "-c", VerifyScript, t.Database, string(b), policy, absent)
	if e != nil || len(out) > 4096 {
		return v, errors.New("direct database verification unavailable")
	}
	var reply struct {
		Verified      bool `json:"verified"`
		Passed        bool `json:"passed"`
		TablesChecked int  `json:"tables_checked"`
	}
	if json.Unmarshal([]byte(out), &reply) != nil || !reply.Verified || reply.TablesChecked < 0 || reply.TablesChecked > len(p.Fixture.Tables) || (reply.Passed && reply.TablesChecked != len(p.Fixture.Tables)) {
		return v, errors.New("direct database confirmation invalid")
	}
	v.Verified = true
	v.Passed = reply.Passed
	v.TablesChecked = reply.TablesChecked
	return v, nil
}
