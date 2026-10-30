package gateway

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type diagnosisFake struct {
	*reconnectFake
	called int
}

func (f *diagnosisFake) SubmitDiagnosis(context.Context, string, string) error {
	f.called++
	if f.called > 1 {
		return errors.New("already submitted")
	}
	return nil
}
func TestDiagnosisDoesNotSubmitRepairOrRevealTruth(t *testing.T) {
	f := &diagnosisFake{reconnectFake: &reconnectFake{}}
	p, _ := NewPolicy([]string{ToolSubmitDiagnosis, ToolSubmit}, nil, Limits{})
	s := &Server{Policy: p, Exec: f}
	_, v := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "db", "cause": "config-invalid"}})
	if !v.OK || s.Submitted() || !strings.Contains(v.Output, "correctness withheld") {
		t.Fatal(v)
	}
	_, v = s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "db", "cause": "config-invalid"}})
	if v.OK {
		t.Fatal("repeated diagnosis")
	}
	_, v = s.Do(context.Background(), Request{Tool: ToolSubmit})
	if !v.OK || !s.Submitted() {
		t.Fatal(v)
	}
	_, v = s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "db", "cause": "config-invalid"}})
	if v.OK || f.called != 2 {
		t.Fatal("call after repair submit")
	}
}
