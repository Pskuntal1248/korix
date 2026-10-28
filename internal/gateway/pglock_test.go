package gateway

import (
	"context"
	"testing"
)

type lockExec struct {
	reconnectFake
	calls int
}

func (f *lockExec) PostgresLockStatus(context.Context, string) (string, error) {
	f.calls++
	return "confirmed", nil
}
func (f *lockExec) ReleasePostgresLock(context.Context, string) (string, error) {
	f.calls++
	return "released", nil
}
func TestLockServiceOnlyGateway(t *testing.T) {
	p, _ := NewPolicy([]string{ToolPostgresLockStatus, ToolReleasePostgresLock}, nil, Limits{})
	x := &lockExec{}
	s := &Server{Policy: p, Exec: x, AllowedServices: map[string]bool{"db": true}}
	for _, tool := range []string{ToolPostgresLockStatus, ToolReleasePostgresLock} {
		for _, a := range []map[string]string{{"service": "api"}, {"service": "db", "pid": "123"}, {"service": "db", "sql": "SELECT 1"}, {"service": "db", "table": "other"}} {
			_, v := s.Do(context.Background(), Request{Tool: tool, Args: a})
			if v.OK {
				t.Fatal(a)
			}
		}
	}
	if x.calls != 0 {
		t.Fatal("unbound action")
	}
	_, v := s.Do(context.Background(), Request{Tool: ToolReleasePostgresLock, Args: map[string]string{"service": "db"}})
	if !v.OK || x.calls != 1 {
		t.Fatal(v, x.calls)
	}
}
