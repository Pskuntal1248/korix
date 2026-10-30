package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdmitAndRunAgreeUnsupportedFaultHasNoEffects(t *testing.T) {
	p, _ := writeScenario(t)
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(b), "type: process_kill, target: app, params: {mode: crash}", "type: resource_limit, target: app, params: {memory: 128m}", 1)), 0600)
	for _, cmd := range []string{"admit", "run"} {
		out := filepath.Join(t.TempDir(), "not-created")
		args := []string{cmd, "--project", filepath.Dir(p)}
		if cmd == "run" {
			args = append(args, "--out", out)
		}
		args = append(args, p)
		c, _, err := do(args...)
		if c != 3 || !strings.Contains(err, "unsupported") {
			t.Fatal(cmd, c, err)
		}
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("output before admission")
		}
	}
}
func TestAdmitCompilesGraphWithoutDockerOrKeys(t *testing.T) {
	c, out, err := do("admit", "--project", "../..", "--runtime-policy", "../../test/multiservice/runtime-policy.json", "../../test/multiservice/scenario.yaml")
	if c != 0 || !strings.Contains(out, `"runnable": true`) || !strings.Contains(out, `"runtime": "docker-graph"`) {
		t.Fatal(c, out, err)
	}
}
