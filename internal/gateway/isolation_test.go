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

func (f *reconnectFake) RestoreServiceCPU(context.Context, string) (string, error) {
	f.calls++
	return "original quota", nil
}
func TestCPURestoreScope(t *testing.T) {
	f := &reconnectFake{}
	p, _ := NewPolicy([]string{ToolRestoreServiceCPU}, nil, Limits{})
	s := &Server{Policy: p, Exec: f, AllowedServices: map[string]bool{"db": true}}
	for _, r := range []Request{{Tool: ToolRestoreServiceCPU, Args: map[string]string{"service": "other"}}, {Tool: ToolRestoreServiceCPU, Args: map[string]string{"service": "db", "cpu": "0"}}} {
		_, v := s.Do(context.Background(), r)
		if v.OK || f.calls != 0 {
			t.Fatal(v)
		}
	}
	_, v := s.Do(context.Background(), Request{Tool: ToolRestoreServiceCPU, Args: map[string]string{"service": "db"}})
	if !v.OK || f.calls != 1 {
		t.Fatal(v)
	}
}

func (f *reconnectFake) SetServiceConfig(context.Context, string, string, string) (string, error) {
	f.calls++
	return "changed", nil
}
func TestJSONConfigRequiresKeyGrant(t *testing.T) {
	f := &reconnectFake{}
	p, _ := NewPolicy([]string{ToolSetServiceConfig}, nil, Limits{})
	s := &Server{Policy: p, Exec: f, AllowedServices: map[string]bool{"db": true}, ServiceConfigKeys: map[string]map[string]bool{"db": {"MODE": true}}}
	for _, args := range []map[string]string{{"service": "db", "key": "OTHER", "value": "x"}, {"service": "outside", "key": "MODE", "value": "x"}} {
		_, v := s.Do(context.Background(), Request{Tool: ToolSetServiceConfig, Args: args})
		if v.OK || f.calls != 0 {
			t.Fatal(v)
		}
	}
	_, v := s.Do(context.Background(), Request{Tool: ToolSetServiceConfig, Args: map[string]string{"service": "db", "key": "MODE", "value": "ok"}})
	if !v.OK || f.calls != 1 {
		t.Fatal(v)
	}
}

func (f *reconnectFake) RestoreSQLiteBackup(context.Context, string) (string, error) {
	return "restored", nil
}
func TestSQLiteRestoreRequiresExplicitServiceAndRejectsPathsSQL(t *testing.T) {
	p, _ := NewPolicy([]string{ToolRestoreSQLite}, nil, Limits{})
	s := Server{Policy: p, Exec: &reconnectFake{}, AllowedServices: map[string]bool{"db": true}}
	for _, args := range []map[string]string{{"service": "other"}, {"service": "db", "archive": "/host/path"}, {"service": "db", "sql": "DROP TABLE anything"}} {
		_, v := s.Do(context.Background(), Request{Tool: ToolRestoreSQLite, Args: args})
		if v.OK {
			t.Fatal("unscoped restore accepted")
		}
	}
	_, v := s.Do(context.Background(), Request{Tool: ToolRestoreSQLite, Args: map[string]string{"service": "db"}})
	if !v.OK {
		t.Fatal(v)
	}
}

func (f *reconnectFake) ReplayAcknowledgedWork(context.Context, string) (string, error) {
	return "replayed", nil
}
func TestReplayRejectsArbitraryRowsPathsAndServices(t *testing.T) {
	p, _ := NewPolicy([]string{ToolReplayAcknowledged}, nil, Limits{})
	s := Server{Policy: p, Exec: &reconnectFake{}, AllowedServices: map[string]bool{"db": true}}
	for _, args := range []map[string]string{{"service": "other"}, {"service": "db", "records": "caller-work"}, {"service": "db", "journal": "/host/file"}} {
		_, v := s.Do(context.Background(), Request{Tool: ToolReplayAcknowledged, Args: args})
		if v.OK {
			t.Fatal("unscoped replay accepted")
		}
	}
	_, v := s.Do(context.Background(), Request{Tool: ToolReplayAcknowledged, Args: map[string]string{"service": "db"}})
	if !v.OK {
		t.Fatal(v)
	}
}
