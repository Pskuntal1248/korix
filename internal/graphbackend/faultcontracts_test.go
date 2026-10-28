package graphbackend

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"testing"
)

func TestUnsupportedCombinationDirectSetupHasNoEffects(t *testing.T) {
	b := NewOS("run-contract-test", t.TempDir(), pol())
	calls := 0
	b.Exec = func(context.Context, ...string) (string, error) { calls++; return "", nil }
	s := &scenario.Scenario{App: scenario.App{Compose: &scenario.Compose{File: "absent.yaml", Service: "api", Port: 8080}}, Faults: []scenario.Fault{{ID: "a", Type: scenario.FaultNetworkIsolation, Target: "db"}, {ID: "b", Type: scenario.FaultProcessKill, Target: "db"}}}
	if e := b.Setup(context.Background(), s); e == nil || calls != 0 {
		t.Fatal(e, calls)
	}
}
