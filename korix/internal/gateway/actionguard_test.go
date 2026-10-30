package gateway

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
)

type guardedExecutor struct {
	calls, guards        int
	guardErr, errorOnSet bool
}

func (g *guardedExecutor) Env(context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}
func (g *guardedExecutor) SetEnv(context.Context, string, string) (string, error) {
	g.calls++
	if g.errorOnSet {
		return "", errors.New("effect uncertain")
	}
	return "changed", nil
}
func (g *guardedExecutor) CheckActionConstraints(context.Context) error {
	g.guards++
	if g.guardErr {
		return errors.New("private runtime detail")
	}
	return nil
}
func TestMutatingToolCheckRunsAfterSuccessAndUncertainEffect(t *testing.T) {
	for _, mode := range []string{"ok", "guard-fails", "effect-fails"} {
		g := &guardedExecutor{guardErr: mode == "guard-fails", errorOnSet: mode == "effect-fails"}
		p, e := NewPolicy([]string{ToolSetEnv, ToolGetEnv, ToolSubmit}, nil, Limits{})
		if e != nil {
			t.Fatal(e)
		}
		s := &Server{Exec: g, Policy: p}
		code, r := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "ok"}})
		if g.calls != 1 || g.guards != 1 {
			t.Fatal(g)
		}
		if mode == "ok" {
			if code != 200 || !r.OK {
				t.Fatal(code, r)
			}
		} else if code != http.StatusBadGateway || r.OK {
			t.Fatal(code, r)
		}
		_, _ = s.Do(context.Background(), Request{Tool: ToolGetEnv})
		if g.guards != 1 {
			t.Fatal("read triggered guard", g)
		}
	}
}
func TestMutationClassification(t *testing.T) {
	for _, tool := range []string{ToolSetEnv, ToolSetServiceEnv, ToolSetServiceConfig, ToolRestartApp, ToolRestartService, ToolReconnectService, ToolRestoreServiceCPU, ToolRestoreSQLite, ToolReplayAcknowledged} {
		if !mutatingTool(tool) {
			t.Fatal(tool)
		}
	}
	for _, tool := range []string{ToolLLM, ToolHTTPGet, ToolServiceLogs, ToolServiceStatus, ToolSubmit, ToolSubmitDiagnosis} {
		if mutatingTool(tool) {
			t.Fatal(tool)
		}
	}
}

func (g *guardedExecutor) ActionConstraintError() error {
	if g.guards > 0 && g.guardErr {
		return errors.New("latched")
	}
	return nil
}
func TestLatchedGuardBlocksNextMutationBeforeEffect(t *testing.T) {
	g := &guardedExecutor{guardErr: true}
	p, _ := NewPolicy([]string{ToolSetEnv}, nil, Limits{})
	s := &Server{Exec: g, Policy: p}
	for i := 0; i < 2; i++ {
		code, r := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "ok"}})
		if code != 502 || r.OK {
			t.Fatal(code, r)
		}
	}
	if g.calls != 1 || g.guards != 1 {
		t.Fatal("later mutation ran", g)
	}
}

func TestActionJournalCorrelatesConcurrentAndRefusedCalls(t *testing.T) {
	p, _ := NewPolicy([]string{ToolGetEnv, ToolSetEnv}, nil, Limits{})
	g := &guardedExecutor{}
	var mu sync.Mutex
	rows := []Action{}
	s := &Server{Exec: g, Policy: p, Record: func(a Action) error { mu.Lock(); defer mu.Unlock(); rows = append(rows, a); return nil }}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.Do(context.Background(), Request{Tool: ToolGetEnv}) }()
	}
	wg.Wait()
	s.Do(context.Background(), Request{Tool: "unsupported-private-name"})
	starts := map[uint64]string{}
	ends := map[uint64]bool{}
	for _, row := range rows {
		if row.Sequence == 0 {
			t.Fatal(row)
		}
		if row.Stage == "started" {
			if _, ok := starts[row.Sequence]; ok {
				t.Fatal("duplicate", row)
			}
			starts[row.Sequence] = row.Tool
		} else {
			if starts[row.Sequence] != row.Tool || ends[row.Sequence] {
				t.Fatal("uncorrelated", row)
			}
			ends[row.Sequence] = true
		}
	}
	if len(starts) != 5 || len(ends) != 5 {
		t.Fatal(rows)
	}
}
