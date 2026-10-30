package gateway

import (
	"context"
	"testing"
)

type metricsFake struct {
	*fakeExec
	calls int
}

func (f *metricsFake) ServiceMetrics(context.Context, string) (string, error) {
	f.calls++
	return `{"cpu_percent":2.5}`, nil
}
func TestResourceObservationScopeAndNoExtraArguments(t *testing.T) {
	p, e := NewPolicy([]string{ToolServiceMetrics}, nil, Limits{})
	if e != nil {
		t.Fatal(e)
	}
	f := &metricsFake{fakeExec: &fakeExec{}}
	s := &Server{Policy: p, Exec: f, AllowedServices: map[string]bool{"db": true}}
	for i, args := range []map[string]string{{"service": "db"}, {"service": "other"}, {"service": "../host"}, {"service": "db", "query": "arbitrary"}, {}} {
		code, r := s.Do(context.Background(), Request{Tool: ToolServiceMetrics, Args: args})
		if i == 0 {
			if code != 200 || !r.OK {
				t.Fatal(code, r)
			}
		} else if code != 403 {
			t.Fatal(i, code, r)
		}
	}
	if f.calls != 1 || mutatingTool(ToolServiceMetrics) {
		t.Fatal(f.calls)
	}
}
