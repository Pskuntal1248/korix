package gateway

import (
	"context"
	"testing"
)

type reconnectFake struct {
	fakeExec
	calls int
}

func (f *reconnectFake) ReconnectService(context.Context, string) (string, error) {
	f.calls++
	return "restored", nil
}
func TestReconnectRequiresAllowlistAndServiceScope(t *testing.T) {
	f := &reconnectFake{}
	p, _ := NewPolicy([]string{ToolReconnectService}, nil, Limits{})
	s := &Server{Policy: p, Exec: f, AllowedServices: map[string]bool{"db": true}}
	for _, r := range []Request{{Tool: ToolReconnectService, Args: map[string]string{"service": "other"}}, {Tool: ToolReconnectService, Args: map[string]string{"service": "db", "network": "host"}}} {
		_, v := s.Do(context.Background(), r)
		if v.OK || f.calls != 0 {
			t.Fatal(v)
		}
	}
	_, v := s.Do(context.Background(), Request{Tool: ToolReconnectService, Args: map[string]string{"service": "db"}})
	if !v.OK || f.calls != 1 {
		t.Fatal(v)
	}
}
