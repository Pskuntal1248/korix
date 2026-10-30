package experiment

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"path/filepath"
	"testing"
)

func TestAttemptSourceResetNewPrivateRootAndImmutableInputs(t *testing.T) {
	r, root := resetFixture(t)
	s, err := scenario.Load("../../test/agent-e2e/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	policy := []byte(`{"operator_policy":"fixture"}`)
	r.PolicySHA256, err = PolicyDigest(policy)
	if err != nil {
		t.Fatal(err)
	}
	r.ScenarioSHA256, err = ScenarioDigest(s)
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	first := filepath.Join(parent, "attempt1")
	second := filepath.Join(parent, "attempt2")
	if err = r.MaterializeAttemptSource(context.Background(), root, first, s, policy); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(first, "app.py"), []byte("private broken candidate"), 0600)
	if err = r.MaterializeAttemptSource(context.Background(), root, second, s, policy); err != nil {
		t.Fatal(err)
	}
	actual, _ := os.ReadFile(filepath.Join(second, "app.py"))
	if string(actual) != "print(1)\n" {
		t.Fatal("candidate leaked into reset", string(actual))
	}
	original, _ := os.ReadFile(filepath.Join(root, "app.py"))
	if string(original) != "print(1)\n" {
		t.Fatal("original changed")
	}
	if err = r.MaterializeAttemptSource(context.Background(), root, first, s, policy); err == nil {
		t.Fatal("existing private source overwritten")
	}
	for _, bad := range []string{"policy", "scenario", "source", "nested"} {
		dest := filepath.Join(parent, bad)
		p := policy
		sc := *s
		switch bad {
		case "policy":
			p = []byte("different")
		case "scenario":
			sc.Metadata.Name = "changed"
		case "source":
			os.WriteFile(filepath.Join(root, "extra"), []byte("x"), 0600)
		case "nested":
			dest = filepath.Join(root, "nested")
		}
		if err = r.MaterializeAttemptSource(context.Background(), root, dest, &sc, p); err == nil {
			t.Fatal("changed declaration accepted", bad)
		}
		if _, err = os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal("wrote before validation", bad)
		}
		os.Remove(filepath.Join(root, "extra"))
	}
}
