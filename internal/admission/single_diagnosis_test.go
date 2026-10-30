package admission

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"path/filepath"
	"strings"
	"testing"
)

func TestSingleAppDiagnosisAdmissionKeepsExpectationPrivate(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load(filepath.Join(root, "test/agent-e2e/scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s.Diagnosis = &diagnosis.Expected{Component: "app", Cause: "private-expected-cause"}
	s.Agent.Tools = append(s.Agent.Tools, "submit_diagnosis")
	plan, e := Compile(s, filepath.Join(root, "test/agent-e2e"), "")
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(plan)
	if strings.Contains(string(raw), s.Diagnosis.Cause) {
		t.Fatal("private expectation in admitted plan")
	}
	s.Diagnosis.Component = "other"
	if _, e = Compile(s, filepath.Join(root, "test/agent-e2e"), ""); e == nil {
		t.Fatal("outside single app")
	}
}

func TestAppLogsNotAnUnscopedGraphLogGrant(t *testing.T) {
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load(filepath.Join(root, "test/multiservice/diagnosis-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s.Agent.Tools = append(s.Agent.Tools, "logs")
	if _, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e == nil || !strings.Contains(e.Error(), "graph observations require") {
		t.Fatal("unscoped graph logs accepted", e)
	}
}
