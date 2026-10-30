package dockercli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestResetConfigPrivateCanonicalReadback(t *testing.T) {
	v := map[string]any{"image": "sha256:" + strings.Repeat("a", 64), "labels": Labels("run-12345678", "app"), "env": []string{"SECRET=never-print", "B=2"}, "entrypoint": []string{"/start"}, "cmd": []string{"one", "two"}, "user": "1000", "workdir": "/app"}
	read := func() (string, error) {
		raw, _ := json.Marshal(v)
		return ResetConfigDigest(context.Background(), func(_ context.Context, args ...string) (string, error) {
			if len(args) != 5 || args[3] != ResetConfigFormat || args[4] != "owned" {
				t.Fatal("unexpected configuration read")
			}
			return string(raw), nil
		}, "owned", "run-12345678")
	}
	baseline, err := read()
	if err != nil {
		t.Fatal(err)
	}
	v["env"] = []string{"B=2", "SECRET=never-print"}
	v["labels"] = Labels("next-12345678", "app")
	raw, _ := json.Marshal(v)
	second, err := ResetConfigDigest(context.Background(), func(context.Context, ...string) (string, error) { return string(raw), nil }, "owned", "next-12345678")
	if err != nil || second != baseline {
		t.Fatal("attempt name/env order changed config identity", err)
	}
	v["labels"] = Labels("run-12345678", "app")
	for _, change := range []struct {
		key   string
		value any
	}{{"env", []string{"B=3", "SECRET=never-print"}}, {"cmd", []string{"two", "one"}}, {"user", "0"}, {"workdir", "/other"}, {"entrypoint", []string{"/other"}}} {
		old := v[change.key]
		v[change.key] = change.value
		got, e := read()
		if e != nil || got == baseline {
			t.Fatal("configuration drift not detected", change.key, e)
		}
		v[change.key] = old
	}
	for _, bad := range []any{[]string{"A=1", "A=2"}, []string{"MALFORMED"}} {
		v["env"] = bad
		if _, e := read(); e == nil {
			t.Fatal("ambiguous env accepted")
		}
	}
	v["env"] = []string{}
	delete(v, "user")
	if _, e := read(); e == nil {
		t.Fatal("missing field accepted")
	}
}
func TestResetConfigUnavailableAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	x := func(context.Context, ...string) (string, error) {
		called = true
		return "", errors.New("private daemon error")
	}
	if _, e := ResetConfigDigest(ctx, x, "owned", "run-12345678"); e == nil || called {
		t.Fatal("cancelled read executed")
	}
	if _, e := ResetConfigDigest(context.Background(), x, "owned", "run-12345678"); e == nil || strings.Contains(e.Error(), "private") {
		t.Fatal("unavailable configuration not safely refused")
	}
}
