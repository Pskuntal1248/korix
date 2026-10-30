package comparison

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileBindsHiddenDiagnosisWithoutPublishingIt(t *testing.T) {
	spec, dir := fixture(t)
	for _, id := range []string{"a", "b"} {
		s, err := scenario.Load(filepath.Join(dir, id+".yaml"))
		if err != nil {
			t.Fatal(err)
		}
		s.Diagnosis = &diagnosis.Expected{Component: "app", Cause: "config-invalid"}
		s.Agent.Tools = append(s.Agent.Tools, "submit_diagnosis")
		raw, err := yaml.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, id+".yaml"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	equal, err := Compile(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(equal)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "config-invalid") || strings.Contains(string(encoded), "diagnosis") {
		t.Fatal("hidden reference leaked")
	}
	for _, c := range equal.Cases {
		if c.Control && (c.Scenario.Agent != nil || c.Scenario.Diagnosis != nil) {
			t.Fatal("control retained agent-only diagnosis")
		}
	}
	s, err := scenario.Load(filepath.Join(dir, "b.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s.Diagnosis.Cause = "process-crash"
	raw, _ := yaml.Marshal(s)
	os.WriteFile(filepath.Join(dir, "b.yaml"), raw, 0600)
	if _, err = Compile(spec, dir); err == nil {
		t.Fatal("different hidden root-cause contracts accepted")
	}
	if equal.CommonDeclarationSHA256 == "" {
		t.Fatal("missing common commitment")
	}
}
