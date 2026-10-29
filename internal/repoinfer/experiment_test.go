package repoinfer

import (
	"context"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/onboarding"
)

func flaskRepoDir(t *testing.T) string {
	t.Helper()
	return writeRepo(t, map[string]string{
		"app.py":           flaskrLikeApp,
		"requirements.txt": "flask\n",
	})
}

func deriveFlask(t *testing.T) (Proposal, Candidates) {
	t.Helper()
	p, c, err := DeriveCandidates(context.Background(), flaskRepoDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return p, c
}

func baseAnswers() ExperimentAnswers {
	return ExperimentAnswers{
		Context: ".", Name: "flask-exp", Port: 8080, ReadinessPath: "/", BusinessPath: "/", PreservePaths: []string{"/login"},
		IncidentID: "service-process-crash", AgentRuntime: "python", Entrypoint: "python /agent/agent.py",
	}
}

func TestExperimentProfileHappy(t *testing.T) {
	p, c := deriveFlask(t)
	prof, err := p.ExperimentProfile(c, baseAnswers())
	if err != nil {
		t.Fatalf("confirmed candidates must emit: %v", err)
	}
	if prof.Incident.ID != "service-process-crash" || prof.Incident.Version != "1" || prof.Incident.Target != "app" || prof.Incident.ExpectedCheck != "business" {
		t.Fatalf("incident binding: %+v", prof.Incident)
	}
	if len(prof.Checks) != 2 || prof.Checks[0].Path != "/" || prof.Checks[1].Path != "/login" {
		t.Fatalf("checks: %+v", prof.Checks)
	}
	if len(prof.Preserve) != 1 || prof.Preserve[0] != "preserve-1" {
		t.Fatalf("preserve: %+v", prof.Preserve)
	}
	if prof.Agent == nil || prof.Agent.Runtime != "python" || prof.Agent.Entrypoint == "" {
		t.Fatalf("agent: %+v", prof.Agent)
	}
	if prof.Single == nil || prof.Single.Build == nil {
		t.Fatalf("app setup must come from the proposal: %+v", prof.Single)
	}
	// The emitted profile must satisfy onboarding.Compile's structural
	// requirements (agent, checks, pinned incident, preservation).
	if prof.Agent == nil || len(prof.Checks) == 0 || prof.Incident.ID == "" || prof.Incident.ExpectedCheck == "" || len(prof.Preserve) == 0 {
		t.Fatal("emitted profile misses a Compile-required field")
	}
	_ = onboarding.Version
}

func TestExperimentProfileRefusesUnknownBusinessPath(t *testing.T) {
	p, c := deriveFlask(t)
	a := baseAnswers()
	a.BusinessPath = "/admin"
	if _, err := p.ExperimentProfile(c, a); err == nil || !strings.Contains(err.Error(), "not a derived check candidate") {
		t.Fatalf("uncandidate business path must refuse: %v", err)
	}
}

func TestExperimentProfileRefusesParameterizedRoute(t *testing.T) {
	p, c := deriveFlask(t)
	a := baseAnswers()
	a.BusinessPath = "/post/<int:id>" // discovered but excluded from check candidates
	if _, err := p.ExperimentProfile(c, a); err == nil {
		t.Fatal("parameterized route must refuse as a business check")
	}
}

func TestExperimentProfileRefusesSamePreserve(t *testing.T) {
	p, c := deriveFlask(t)
	a := baseAnswers()
	a.PreservePaths = []string{"/"}
	if _, err := p.ExperimentProfile(c, a); err == nil || !strings.Contains(err.Error(), "unrelated") {
		t.Fatalf("same preserve/business route must refuse: %v", err)
	}
}

func TestExperimentProfileRefusesUnderivedIncident(t *testing.T) {
	p, c := deriveFlask(t)
	a := baseAnswers()
	a.IncidentID = "dependency-sqlite-table-loss" // graph recipe, no sqlite trait here
	if _, err := p.ExperimentProfile(c, a); err == nil || !strings.Contains(err.Error(), "not single-app-compatible") && !strings.Contains(err.Error(), "not") {
		t.Fatalf("underived incident must refuse: %v", err)
	}
}

func TestExperimentProfileRefusesCrashWithKey(t *testing.T) {
	p, c := deriveFlask(t)
	a := baseAnswers()
	a.IncidentKey = "FLASK_ENV"
	if _, err := p.ExperimentProfile(c, a); err == nil || !strings.Contains(err.Error(), "no key/value") {
		t.Fatalf("process-crash with key must refuse: %v", err)
	}
}

func TestExperimentProfileRefusesMissingEntrypoint(t *testing.T) {
	p, c := deriveFlask(t)
	a := baseAnswers()
	a.Entrypoint = ""
	if _, err := p.ExperimentProfile(c, a); err == nil || !strings.Contains(err.Error(), "entrypoint") {
		t.Fatalf("missing entrypoint must refuse: %v", err)
	}
}
