package dockerbackend

import (
	"context"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

func TestStartupEnvironmentSurvivesFaultRepairAndReset(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	b.InitialEnv = map[string]string{"DB_HOST": "db", "MODE": "safe"}
	if e := b.Setup(context.Background(), scn("image")); e != nil {
		t.Fatal(e)
	}
	b.InitialEnv["DB_HOST"] = "caller-change"
	env, e := b.Env(context.Background())
	if e != nil || env["DB_HOST"] != "db" || env["MODE"] != "safe" {
		t.Fatal(env, e)
	}
	inj, e := b.Inject(context.Background(), scenario.Fault{Type: scenario.FaultConfigFailure, Params: map[string]string{"key": "MODE", "value": "broken"}})
	if e != nil || !inj.Applied {
		t.Fatal(inj, e)
	}
	if _, e = b.SetEnv(context.Background(), "MODE", "fixed"); e != nil {
		t.Fatal(e)
	}
	env, _ = b.Env(context.Background())
	if env["DB_HOST"] != "db" || env["MODE"] != "fixed" {
		t.Fatal(env)
	}
	if e = b.Reset(context.Background()); e != nil {
		t.Fatal(e)
	}
	env, _ = b.Env(context.Background())
	if env["DB_HOST"] != "db" || env["MODE"] != "safe" {
		t.Fatal(env)
	}
	if !strings.Contains(strings.Join(f.calls, "\n"), "-e DB_HOST=db") {
		t.Fatal(f.calls)
	}
}
func TestInvalidStartupEnvironmentRefusedBeforeDocker(t *testing.T) {
	calls := 0
	b := &Backend{RunID: rid, InitialEnv: map[string]string{"PASSWORD": "private"}, Exec: func(context.Context, ...string) (string, error) { calls++; return "", nil }}
	if e := b.Setup(context.Background(), scn("image")); e == nil || calls != 0 {
		t.Fatal(e, calls)
	}
}
