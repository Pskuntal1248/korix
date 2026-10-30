package dockerbackend

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"sync"
	"testing"
)

func TestDiagnosisSingleAppFreezesOneCandidate(t *testing.T) {
	b := &Backend{}
	if b.SubmitDiagnosis(context.Background(), "app", "candidate") == nil {
		t.Fatal("undeclared diagnosis accepted")
	}
	b.diagnosisEnabled = true
	if b.SubmitDiagnosis(context.Background(), "other", "candidate") == nil {
		t.Fatal("outside component")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if b.SubmitDiagnosis(ctx, "app", "candidate") == nil {
		t.Fatal("cancelled")
	}
	var wg sync.WaitGroup
	success := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); success <- b.SubmitDiagnosis(context.Background(), "app", "wrong") == nil }()
	}
	wg.Wait()
	close(success)
	count := 0
	for ok := range success {
		if ok {
			count++
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
	candidate := b.DiagnosisSubmission()
	candidate.Cause = "changed"
	if b.DiagnosisSubmission().Cause != "wrong" {
		t.Fatal("mutable frozen candidate")
	}
	verdict := diagnosis.Evaluate(diagnosis.Expected{Component: "app", Cause: "expected"}, b.DiagnosisSubmission())
	if verdict.Passed || !verdict.Submitted || !verdict.Verified {
		t.Fatal(verdict)
	}
}
