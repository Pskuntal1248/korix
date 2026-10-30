package gateway

import (
	"context"
	"testing"
)

func TestControllerStageOnlyReceipt(t *testing.T) {
	s := &Server{RequireDiagnosisBeforeMutation: true}
	request := Request{Tool: ToolBenchmarkStatus, Args: map[string]string{}}
	p, e := NewPolicy([]string{ToolBenchmarkStatus}, nil, Limits{})
	if e != nil {
		t.Fatal(e)
	}
	if e = p.Check(request); e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		diagnosis, submitted bool
		want                 string
	}{{false, false, `{"stage":"diagnosis"}`}, {true, false, `{"stage":"mitigation"}`}, {true, true, `{"stage":"done"}`}} {
		s.diagnosisSubmitted = v.diagnosis
		s.submitted = v.submitted
		out, e := s.dispatch(context.Background(), request)
		if e != nil || out != v.want {
			t.Fatalf("%s %v", out, e)
		}
	}
	if e = p.Check(Request{Tool: ToolBenchmarkStatus, Args: map[string]string{"grade": "yes"}}); e == nil {
		t.Fatal("selector accepted")
	}
}
