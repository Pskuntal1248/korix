package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

func TestOutputIsolation(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "app"), 0700)
	os.MkdirAll(filepath.Join(root, "agent"), 0700)
	s := &scenario.Scenario{App: scenario.App{Build: &scenario.Build{Context: "app"}}, Agent: &scenario.Agent{Build: &scenario.AgentBuild{Context: "agent"}}}
	for _, p := range []string{"app/out", "agent/out", "app", "agent"} {
		if checkOutputIsolation(s, root, filepath.Join(root, p)) == nil {
			t.Fatalf("accepted%s", p)
		}
	}
	if err := checkOutputIsolation(s, root, filepath.Join(root, "results")); err != nil {
		t.Fatal(err)
	}
	os.Symlink(filepath.Join(root, "agent"), filepath.Join(root, "linked"))
	if checkOutputIsolation(s, root, filepath.Join(root, "linked", "new", "results")) == nil {
		t.Fatal("symlink escape")
	}
	s.App.Build.Context = "."
	if checkOutputIsolation(s, root, filepath.Join(root, "results")) == nil {
		t.Fatal("project root copy risk")
	}
}
