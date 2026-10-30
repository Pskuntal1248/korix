package dockercli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strings"
)

// ResetConfigFormat excludes the generated hostname, port/IP assignment and
// resource names. Values are private controller evidence, never report fields.
// It is configuration identity only, not filesystem/data/topology equivalence.
const ResetConfigFormat = `{"image":{{json .Image}},"labels":{{json .Config.Labels}},"env":{{json .Config.Env}},"entrypoint":{{json .Config.Entrypoint}},"cmd":{{json .Config.Cmd}},"user":{{json .Config.User}},"workdir":{{json .Config.WorkingDir}}}`

// ResetConfigDigest reads actual container configuration. Run labels establish
// ownership but are not hashed since each attempt has a different resource ID.
// Environment ordering is immaterial; duplicate keys are refused as ambiguous.
// Command/entrypoint ordering and null versus an explicit empty list are kept.
func ResetConfigDigest(ctx context.Context, x Exec, name, runID string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if x == nil || !ValidRunID(runID) || name == "" || strings.HasPrefix(name, "-") {
		return "", errors.New("owned reset configuration required")
	}
	out, err := x(ctx, "container", "inspect", "--format", ResetConfigFormat, name)
	if err != nil || len(out) > 65536 {
		return "", errors.New("reset configuration observation unavailable")
	}
	var v struct {
		Image      string            `json:"image"`
		Labels     map[string]string `json:"labels"`
		Env        []string          `json:"env"`
		Entrypoint []string          `json:"entrypoint"`
		Cmd        []string          `json:"cmd"`
		User       string            `json:"user"`
		Workdir    string            `json:"workdir"`
	}
	var fields map[string]json.RawMessage
	// Reject duplicate top-level keys, rather than accepting the last value.
	decoder := json.NewDecoder(strings.NewReader(out))
	token, e := decoder.Token()
	if e != nil || token != json.Delim('{') {
		return "", errors.New("reset configuration object required")
	}
	keys := map[string]bool{}
	for decoder.More() {
		token, e = decoder.Token()
		key, ok := token.(string)
		if e != nil || !ok || keys[key] {
			return "", errors.New("reset configuration fields ambiguous")
		}
		keys[key] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return "", errors.New("reset configuration field invalid")
		}
	}
	if _, e = decoder.Token(); e != nil {
		return "", errors.New("reset configuration invalid")
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return "", errors.New("reset configuration trailing data")
	}

	if json.Unmarshal([]byte(out), &fields) != nil || len(fields) != 7 || json.Unmarshal([]byte(out), &v) != nil || !imageIDPattern.MatchString(v.Image) || v.Labels[LabelRun] != runID || v.Labels[LabelManaged] != "true" || v.Labels[LabelRole] != "app" {
		return "", errors.New("reset configuration identity invalid")
	}
	for _, key := range []string{"image", "labels", "env", "entrypoint", "cmd", "user", "workdir"} {
		if _, ok := fields[key]; !ok {
			return "", errors.New("reset configuration field missing")
		}
	}
	for _, key := range []string{"image", "labels", "user", "workdir"} {
		if bytes.Equal(bytes.TrimSpace(fields[key]), []byte("null")) {
			return "", errors.New("reset configuration value missing")
		}
	}
	// Struct has seven projected fields, not an open-ended inspect document.
	seen := map[string]bool{}
	for _, entry := range v.Env {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || k == "" || seen[k] {
			return "", errors.New("reset environment ambiguous")
		}
		seen[k] = true
	}
	sort.Strings(v.Env)
	v.Labels = nil
	raw, err := json.Marshal(v)
	if err != nil {
		return "", errors.New("reset configuration encoding unavailable")
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}
