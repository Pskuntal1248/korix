package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func do(args ...string) (int, string, string) {
	var o, e bytes.Buffer
	c := run(args, &o, &e)
	return c, o.String(), e.String()
}

func TestValidateOK(t *testing.T) {
	c, out, _ := do("validate", "../../examples/custom-fault.yaml")
	if c != 0 || !strings.HasPrefix(out, "ok: shop-db-unreachable") {
		t.Fatalf("%d %q", c, out)
	}
}

func TestValidateReportsProblems(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.yaml")
	os.WriteFile(p, []byte("apiVersion: korix/v1alpha1\nkind: Scenario\nmetadata: {name: x}\nmode: resilience\n"), 0o600)
	c, _, errs := do("validate", p)
	if c != 1 || !strings.Contains(errs, "problem") || !strings.Contains(errs, "checks:") {
		t.Fatalf("%d %q", c, errs)
	}
}

func TestValidateMissingFileAndTypo(t *testing.T) {
	if c, _, e := do("validate", "/nope.yaml"); c != 1 || !strings.Contains(e, "error:") {
		t.Fatalf("%d %q", c, e)
	}
	p := filepath.Join(t.TempDir(), "typo.yaml")
	os.WriteFile(p, []byte("apiVersion: korix/v1alpha1\nbogus: 1\n"), 0o600)
	if c, _, e := do("validate", p); c != 1 || !strings.Contains(e, "bogus") {
		t.Fatalf("%d %q", c, e)
	}
}

func TestPlanOutput(t *testing.T) {
	c, out, _ := do("plan", "../../examples/resilience.yaml")
	if c != 0 || !strings.Contains(out, "Agent runs: 0") || !strings.Contains(out, "observe") {
		t.Fatalf("%d %q", c, out)
	}
	c, out, _ = do("plan", "--json", "../../examples/benchmark.yaml")
	if c != 0 || !strings.Contains(out, `"runs": 6`) {
		t.Fatalf("%d %q", c, out)
	}
}

func TestRunRefusesAgentModesWithoutTouchingDocker(t *testing.T) {
	c, _, e := do("run", "../../examples/custom-fault.yaml")
	if c != 3 || !strings.Contains(e, "container") {
		t.Fatalf("%d %q", c, e)
	}
	c, _, e = do("run", "../../examples/benchmark.yaml")
	if c != 3 || !strings.Contains(e, "single-run admission") {
		t.Fatalf("%d %q", c, e)
	}
}

func TestUsageAndUnknown(t *testing.T) {
	if c, _, _ := do(); c != 2 {
		t.Fatal("no args should exit 2")
	}
	if c, _, e := do("frobnicate"); c != 2 || !strings.Contains(e, "unknown command") {
		t.Fatalf("%d %q", c, e)
	}
	if c, o, _ := do("version"); c != 0 || !strings.Contains(o, "korix") {
		t.Fatalf("%d %q", c, o)
	}
}

func TestValidateProjectChecksFiles(t *testing.T) {
	dir := t.TempDir()
	c, _, e := do("validate", "--project", dir, "../../examples/custom-fault.yaml")
	if c != 1 || !strings.Contains(e, "does not exist") {
		t.Fatalf("%d %q", c, e)
	}
	c, o, _ := do("validate", "../../examples/custom-fault.yaml")
	if c != 0 || !strings.Contains(o, "files were not checked") {
		t.Fatalf("%d %q", c, o)
	}
}
