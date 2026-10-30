package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepairExperimentFailsClosedBeforeAnyEffectsWithoutResetIdentity(t *testing.T) {
	dir := t.TempDir()
	scenarioPath := filepath.Join(dir, "s.yaml")
	if e := os.WriteFile(scenarioPath, []byte(strings.Replace(agentYAML, "  health: {path: /}", "  health: {path: /}\n  writable_paths: [/tmp]", 1)), 0600); e != nil {
		t.Fatal(e)
	}
	output := filepath.Join(dir, "out")
	code, _, errw := do("run", "--project", dir, "--out", output, "--experiment", "exp", "--experiment-budget", filepath.Join(dir, "not-read.json"), "--attempts", "2", scenarioPath)
	if code != 3 || !strings.Contains(errw, "reset identity") {
		t.Fatal(code, errw)
	}
	if _, e := os.Stat(output); !os.IsNotExist(e) {
		t.Fatal("effects before reset verification")
	}
}
func TestRepairExperimentFlagsRequireCompleteExplicitBounds(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.yaml")
	os.WriteFile(p, []byte(strings.Replace(agentYAML, "  health: {path: /}", "  health: {path: /}\n  writable_paths: [/tmp]", 1)), 0600)
	code, _, _ := do("run", "--attempts", "2", p)
	if code != 2 {
		t.Fatal(code)
	}
}
