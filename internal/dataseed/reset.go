package dataseed

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
)

//go:embed reset.py
var ResetScript string

// VerifyReset checks the exact logical fixture including no extra schema
// objects/rows/files. It is intentionally stronger than preserve-original, but
// not a byte digest of a Docker volume or complete application-state proof.
func VerifyReset(ctx context.Context, t Target, p Prepared, exec Exec) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := t.Validate(); err != nil {
		return "", err
	}
	if exec == nil {
		return "", errors.New("reset data executor required")
	}
	raw, err := json.Marshal(p.Fixture)
	if err != nil {
		return "", err
	}
	checked, err := Parse(bytes.NewReader(raw))
	if err != nil || checked.SHA256 != p.SHA256 || checked.Rows != p.Rows {
		return "", errors.New("reset fixture changed")
	}
	out, err := exec(ctx, "python3", "-c", ResetScript, t.Database, string(raw))
	if err != nil || len(out) > 4096 {
		return "", errors.New("reset logical data readback unavailable")
	}
	var result struct {
		Verified bool `json:"verified"`
		Passed   bool `json:"passed"`
	}
	if json.Unmarshal([]byte(out), &result) != nil || !result.Verified || !result.Passed {
		return "", errors.New("reset logical data mismatch")
	}
	return checked.SHA256, nil
}
