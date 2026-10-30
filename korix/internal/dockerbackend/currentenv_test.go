package dockerbackend

import (
	"context"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/gateway"
)

var _ gateway.Executor = (*Backend)(nil)

func TestSetEnvKeepsAnInjectedFaultAndNeverEchoesTheValue(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	ctx := context.Background()
	if err := b.Setup(ctx, scn("img")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Inject(ctx, envFault(map[string]string{"key": "DB_HOST", "value": "bad-host"})); err != nil {
		t.Fatal(err)
	}
	note, err := b.SetEnv(ctx, "CACHE_MODE", secretValue)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(note, secretValue) || !strings.Contains(note, "recreated") {
		t.Fatalf("note: %s", note)
	}
	env, _ := b.Env(ctx)
	if env["DB_HOST"] != "bad-host" || env["CACHE_MODE"] != secretValue {
		t.Fatalf("current config lost the injected fault or the change: %v", env)
	}
	// The last docker run must carry BOTH variables (not rebuilt from base).
	var last string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "run ") {
			last = c
		}
	}
	if !strings.Contains(last, "DB_HOST=bad-host") || !strings.Contains(last, "CACHE_MODE=") {
		t.Fatalf("recreate did not use the current config: %s", last)
	}
}

func TestSetEnvCanOverrideTheFaultedVariableAndResetRestoresBase(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	ctx := context.Background()
	_ = b.Setup(ctx, scn("img"))
	_, _ = b.Inject(ctx, envFault(map[string]string{"key": "DB_HOST", "value": "bad-host"}))
	if _, err := b.SetEnv(ctx, "DB_HOST", "good-host"); err != nil {
		t.Fatal(err)
	}
	if env, _ := b.Env(ctx); env["DB_HOST"] != "good-host" {
		t.Fatalf("%v", env)
	}
	if err := b.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if env, _ := b.Env(ctx); len(env) != 0 {
		t.Fatalf("reset must restore the base config: %v", env)
	}
}

func TestEnvAndSetEnvBeforeSetupAreErrors(t *testing.T) {
	b, _ := setup(t, &fake{})
	if _, err := b.Env(context.Background()); err == nil {
		t.Error("env before setup")
	}
	if _, err := b.SetEnv(context.Background(), "A", "b"); err == nil {
		t.Error("set_env before setup")
	}
}
