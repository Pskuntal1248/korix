package admission

import (
	"github.com/Pskuntal1248/korix/internal/scenario"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompositionAdmissionRejectsBeforeMissingProjectRead(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load(filepath.Join(root, "test/multiservice/network-isolation-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s.Faults = append(s.Faults, scenario.Fault{ID: "overlap", Type: scenario.FaultProcessKill, Target: s.Faults[0].Target})
	_, e = Compile(s, filepath.Join(t.TempDir(), "does-not-exist"), "missing-policy.json")
	if e == nil || !strings.Contains(e.Error(), "isolated target") {
		t.Fatal(e)
	}
}
