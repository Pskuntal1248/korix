package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// phaseFake validates submissions like the graph backend does: empty
// component/cause is malformed, and a second submission is refused.
type phaseFake struct {
	fakeExec
	mu        sync.Mutex
	diagnosis int
}

func (f *phaseFake) SubmitDiagnosis(_ context.Context, component, cause string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if component == "" || cause == "" {
		return errors.New("diagnosis needs a component and a cause")
	}
	if f.diagnosis > 0 {
		return errors.New("diagnosis already submitted")
	}
	f.diagnosis++
	return nil
}

func (f *phaseFake) diagnosisCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.diagnosis
}

func phaseServer(t *testing.T, require bool) (*Server, *phaseFake) {
	t.Helper()
	p, err := NewPolicy([]string{ToolSubmitDiagnosis, ToolSetEnv, ToolGetEnv}, nil, Limits{CallTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	f := &phaseFake{fakeExec: fakeExec{env: map[string]string{"MODE": "broken"}}}
	return &Server{Policy: p, Exec: f, VisibleEnv: map[string]bool{"MODE": true}, RequireDiagnosisBeforeMutation: require}, f
}

// Sequencing gate: with a declared diagnosis phase, mutating tools are
// locked until a diagnosis validates; read-only tools stay open throughout.
func TestPhaseGateLocksMutationUntilDiagnosisSubmitted(t *testing.T) {
	s, f := phaseServer(t, true)

	st, v := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}})
	if v.OK || st != http.StatusConflict || f.setKey != "" || !strings.Contains(v.Error, "diagnosis") {
		t.Fatalf("mutation before diagnosis: %d %+v", st, v)
	}
	if _, v := s.Do(context.Background(), Request{Tool: ToolGetEnv}); !v.OK {
		t.Fatalf("read-only tool must stay open: %+v", v)
	}
	// Malformed submissions do not unlock.
	for _, args := range []map[string]string{{"component": "", "cause": "x"}, {"component": "api", "cause": ""}} {
		if _, v := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: args}); v.OK {
			t.Fatalf("malformed submission accepted: %+v", v)
		}
	}
	if _, v := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}}); v.OK {
		t.Fatal("malformed submission unlocked the repair phase")
	}
	// A valid submission unlocks; a repeat is refused and the phase stays open.
	if _, v := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "config-invalid"}}); !v.OK {
		t.Fatalf("valid submission: %+v", v)
	}
	if _, v := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "config-invalid"}}); v.OK {
		t.Fatal("repeated submission accepted")
	}
	if _, v := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}}); !v.OK || f.setValue != "fixed" {
		t.Fatalf("mutation after diagnosis: %+v", v)
	}
}

// Without a declared diagnosis phase the gate is inert.
func TestPhaseGateInertWithoutRequirement(t *testing.T) {
	s, f := phaseServer(t, false)
	if _, v := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}}); !v.OK || f.setKey == "" {
		t.Fatalf("unrequired gate changed behavior: %+v", v)
	}
}

// Undeclared tools are denied by policy in either phase: an unknown
// mutation path cannot bypass the gate.
func TestPhaseGateDeniesUndeclaredTools(t *testing.T) {
	s, _ := phaseServer(t, true)
	if _, v := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "c"}}); !v.OK {
		t.Fatalf("setup submission: %+v", v)
	}
	for _, tool := range []string{"shell", "write_file", "nonsense"} {
		if _, v := s.Do(context.Background(), Request{Tool: tool, Args: map[string]string{"key": "k", "value": "v"}}); v.OK {
			t.Fatalf("undeclared tool %q dispatched after diagnosis: %+v", tool, v)
		}
	}
}

// Concurrent submissions and mutations: exactly one diagnosis wins, and no
// mutation runs before it.
func TestPhaseGateConcurrentSubmissions(t *testing.T) {
	s, f := phaseServer(t, true)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "c"}})
		}()
		go func() {
			defer wg.Done()
			s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "fixed"}})
		}()
	}
	wg.Wait()
	if n := f.diagnosisCount(); n != 1 {
		t.Fatalf("diagnosis submissions = %d, want 1", n)
	}
	// After the race, the phase is unlocked and state is coherent.
	if _, v := s.Do(context.Background(), Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": "again"}}); !v.OK {
		t.Fatalf("post-race mutation: %+v", v)
	}
}

type countingLedger struct {
	mu    sync.Mutex
	steps int
	max   int
}

func (l *countingLedger) Step() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.steps++
	if l.steps > l.max {
		return errors.New("experiment step/time bound reached; stopping")
	}
	return nil
}

// Engine steps are enforced across the experiment: every non-llm tool call
// consumes one step, llm calls reserve through the broker instead, and
// exhaustion refuses further calls.
func TestExperimentStepBoundEnforcedAtGateway(t *testing.T) {
	p, err := NewPolicy([]string{ToolGetEnv, ToolLLM}, nil, Limits{CallTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	l := &countingLedger{max: 2}
	f := &fakeExec{env: map[string]string{"MODE": "broken"}}
	s := &Server{Policy: p, Exec: f, VisibleEnv: map[string]bool{"MODE": true}, Broker: &fakeBroker{}, Ledger: l}
	st, v := s.Do(context.Background(), Request{Tool: ToolLLM, Args: map[string]string{"prompt": "x"}})
	if !v.OK || l.steps != 0 {
		t.Fatalf("llm must reserve through the broker, not the step counter: %d %+v %d", st, v, l.steps)
	}
	for i := 0; i < 2; i++ {
		if _, v := s.Do(context.Background(), Request{Tool: ToolGetEnv}); !v.OK {
			t.Fatalf("step %d: %+v", i, v)
		}
	}
	st, v = s.Do(context.Background(), Request{Tool: ToolGetEnv})
	if v.OK || st != http.StatusTooManyRequests {
		t.Fatalf("step bound not enforced: %d %+v", st, v)
	}
}

func TestDiagnosisPhaseCannotBeSkippedByRepairSubmit(t *testing.T) {
	s, _ := phaseServer(t, true)
	s.Policy.Allowed[ToolSubmit] = true
	if st, v := s.Do(context.Background(), Request{Tool: ToolSubmit}); st != http.StatusConflict || v.OK || s.Submitted() {
		t.Fatal("repair ended without diagnosis", st, v)
	}
	if _, v := s.Do(context.Background(), Request{Tool: ToolSubmitDiagnosis, Args: map[string]string{"component": "api", "cause": "config-invalid"}}); !v.OK {
		t.Fatal(v)
	}
	if _, v := s.Do(context.Background(), Request{Tool: ToolSubmit}); !v.OK || !s.Submitted() {
		t.Fatal(v)
	}
}
func TestDiagnosisPhaseTreatsGenericExecutionAsMutation(t *testing.T) {
	s, _ := phaseServer(t, true)
	s.Policy.Allowed[ToolShell] = true
	s.Policy.Allowed[ToolWriteFile] = true
	s.Policy.WritableRoots = []string{"/data"}
	for _, r := range []Request{{Tool: ToolShell, Args: map[string]string{"command": "echo mutable"}}, {Tool: ToolWriteFile, Args: map[string]string{"path": "/data/value", "content": "mutable"}}} {
		if st, v := s.Do(context.Background(), r); st != http.StatusConflict || v.OK {
			t.Fatal("generic mutation bypassed diagnosis", st, v)
		}
	}
}
