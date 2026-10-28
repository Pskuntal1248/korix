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

type Verification struct {
	Verified      bool   `json:"verified"`
	Passed        bool   `json:"passed"`
	TablesChecked int    `json:"tables_checked"`
	FixtureSHA256 string `json:"fixture_sha256"`
}

func Verify(ctx context.Context, t Target, p Prepared, exec Exec) (Verification, error) {
	v := Verification{FixtureSHA256: p.SHA256}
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
	out, e := exec(ctx, "python3", "-c", VerifyScript, t.Database, string(b))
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
