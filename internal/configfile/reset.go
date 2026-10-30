package configfile

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed reset.py
var ResetScript string

// VerifyReset is exact logical config and root-file closure, not a byte-level
// volume identity or a verification of arbitrary process/filesystem state.
func VerifyReset(ctx context.Context, p Plan, x Exec) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if x == nil || p.SHA256 == "" || len(p.Config.Values) == 0 {
		return "", errors.New("explicit reset config plan required")
	}
	raw, err := json.Marshal(p.Config.Values)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != p.SHA256 {
		return "", errors.New("reset config declaration changed")
	}
	out, err := x(ctx, "python3", "-c", ResetScript, p.Config.File, string(raw))
	if err != nil || len(out) > 4096 {
		return "", errors.New("reset logical config readback unavailable")
	}
	var result struct {
		Verified bool `json:"verified"`
		Passed   bool `json:"passed"`
	}
	if json.Unmarshal([]byte(out), &result) != nil || !result.Verified || !result.Passed {
		return "", errors.New("reset logical config mismatch")
	}
	return p.SHA256, nil
}
