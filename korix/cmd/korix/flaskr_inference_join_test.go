package main

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
)

// The Flaskr E2E must onboard from the repository through inference, not
// from a hand-written app fixture. This test derives the application setup
// from the fixture's app/ directory with repoinfer, resolves the one
// blocking question (container port) with an explicit operator answer, and
// proves the compiled admission matches the hand-authored fixture on every
// application-facing field. Experiment sections stay operator-authored and
// are copied from the fixture unchanged.
func TestFlaskrOnboardingJoinsThroughInference(t *testing.T) {
	root := filepath.Join("..", "..", "test", "flaskr-model")
	hand, e := onboarding.Load(filepath.Join(root, "profile.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	p, e := repoinfer.Propose(context.Background(), filepath.Join(root, "app"))
	if e != nil {
		t.Fatal(e)
	}
	if p.Stack != "dockerfile" || p.ExistingDockerfile != "Dockerfile" {
		t.Fatalf("fixture app should infer existing-Dockerfile stack, got %q %q", p.Stack, p.ExistingDockerfile)
	}
	if p.Ready {
		t.Fatal("fixture Dockerfile has no EXPOSE; inference must block on the port question")
	}
	inferred, e := p.OnboardingProfile(repoinfer.OnboardingAnswers{
		Context:       "app",
		Name:          hand.Name,
		Port:          8080,
		ReadinessPath: "/",
		Editable:      []string{"flaskr/blog.py"},
		WritablePaths: append([]string(nil), hand.Single.WritablePaths...),
	})
	if e != nil {
		t.Fatal(e)
	}
	// Application-facing setup must equal the hand fixture exactly.
	if !reflect.DeepEqual(inferred.Single.Build, hand.Single.Build) {
		t.Fatalf("build differs: inferred %+v hand %+v", inferred.Single.Build, hand.Single.Build)
	}
	if inferred.Single.Health != hand.Single.Health {
		t.Fatalf("health differs: inferred %+v hand %+v", inferred.Single.Health, hand.Single.Health)
	}
	if !reflect.DeepEqual(inferred.Single.Source.Inputs, hand.Single.Source.Inputs) {
		t.Fatalf("inputs differ:\ninferred %v\nhand %v", inferred.Single.Source.Inputs, hand.Single.Source.Inputs)
	}
	if !reflect.DeepEqual(inferred.Single.Source.Editable, hand.Single.Source.Editable) {
		t.Fatalf("editable differs: inferred %v hand %v", inferred.Single.Source.Editable, hand.Single.Source.Editable)
	}
	// Experiment sections are operator-authored; copy them and compile both.
	inferred.Incident, inferred.Agent = hand.Incident, hand.Agent
	inferred.Checks, inferred.Preserve, inferred.Limits = hand.Checks, hand.Preserve, hand.Limits
	ci, e := onboarding.Compile(inferred, root, "")
	if e != nil {
		t.Fatal("inferred profile does not compile:", e)
	}
	ch, e := onboarding.Compile(hand, root, "")
	if e != nil {
		t.Fatal("hand profile does not compile:", e)
	}
	if !ci.Admission.Runnable || !reflect.DeepEqual(ci.Scenario.App, ch.Scenario.App) {
		t.Fatal("inferred onboarding compiled app differs from hand fixture")
	}
}

func TestOnboardingProfileRefusesUnresolved(t *testing.T) {
	root := filepath.Join("..", "..", "test", "flaskr-model")
	p, e := repoinfer.Propose(context.Background(), filepath.Join(root, "app"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.OnboardingProfile(repoinfer.OnboardingAnswers{Context: "app", Name: "x", ReadinessPath: "/"}); e == nil {
		t.Fatal("unanswered blocking port question must refuse, not guess")
	}
	if _, e = p.OnboardingProfile(repoinfer.OnboardingAnswers{Context: "app", Name: "x", Port: 8080, ReadinessPath: "/", Editable: []string{"secrets.env"}}); e == nil {
		t.Fatal("editable path outside inferred inputs must refuse")
	}
	if _, e = p.OnboardingProfile(repoinfer.OnboardingAnswers{Context: "app", Name: "x", Port: 8080, ReadinessPath: "no-slash"}); e == nil {
		t.Fatal("non-path readiness must refuse")
	}
	if _, e = p.OnboardingProfile(repoinfer.OnboardingAnswers{Name: "x", Port: 8080, ReadinessPath: "/"}); e == nil {
		t.Fatal("missing build context must refuse")
	}
}
