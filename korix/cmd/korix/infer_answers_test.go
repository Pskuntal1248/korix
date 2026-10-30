package main

import (
	"bytes"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"path/filepath"
	"reflect"
	"testing"
)

func TestInferReviewedAnswersExactFlaskr(t *testing.T) {
	root := filepath.Join("..", "..", "test", "flaskr-model")
	var out, errw bytes.Buffer
	rc := inferCmd([]string{"--emit-experiment", "--answers-profile", filepath.Join(root, "profile.yaml"), "--business-path", "/", filepath.Join(root, "app")}, &out, &errw)
	if rc != 0 {
		t.Fatalf("rc=%d %s", rc, errw.String())
	}
	got, err := onboarding.Parse(&out)
	if err != nil {
		t.Fatal(err)
	}
	want := emittedFlaskrProfile(t, root)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CLI profile differs from contract fixture")
	}
}
func TestInferReviewedAnswersRefusesMissingBusinessRoute(t *testing.T) {
	root := filepath.Join("..", "..", "test", "flaskr-model")
	var out, errw bytes.Buffer
	rc := inferCmd([]string{"--emit-experiment", "--answers-profile", filepath.Join(root, "profile.yaml"), filepath.Join(root, "app")}, &out, &errw)
	if rc == 0 || out.Len() != 0 {
		t.Fatal("command oracle must require explicit confirmed route")
	}
}
