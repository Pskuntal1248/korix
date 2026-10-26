package dockerbackend

import (
	"context"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

const secretValue = "s3cr3t-value-xyz"

func envFault(params map[string]string) scenario.Fault {
	return scenario.Fault{ID: "cfg", Type: scenario.FaultConfigFailure, Target: "app", Params: params}
}

func TestEnvFaultRecreatesAppAppliedByInspectAndRedacted(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	ctx := context.Background()
	if err := b.Setup(ctx, scn("img")); err != nil {
		t.Fatal(err)
	}
	old := b.CheckEnv().BaseURL
	f.addrs = []string{"127.0.0.1:55555"}
	inj, err := b.Inject(ctx, envFault(map[string]string{"key": "DB_PASSWORD_HOST", "value": secretValue}))
	if err != nil || !inj.Applied {
		t.Fatalf("inj=%+v err=%v", inj, err)
	}
	if strings.Contains(inj.Evidence, secretValue) {
		t.Fatalf("evidence leaks the value: %s", inj.Evidence)
	}
	if b.CheckEnv().BaseURL == old || !strings.Contains(b.CheckEnv().BaseURL, "55555") {
		t.Fatalf("BaseURL not refreshed: %s -> %s", old, b.CheckEnv().BaseURL)
	}
	if !strings.Contains(inj.Evidence, "filesystem state is not preserved") {
		t.Fatalf("evidence must state the fresh-state limit: %s", inj.Evidence)
	}
}

func TestEnvFaultAppliedEvenWhenAppDoesNotStart(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	ctx := context.Background()
	_ = b.Setup(ctx, scn("img"))
	f.exitsOnRun = true
	inj, err := b.Inject(ctx, envFault(map[string]string{"key": "MODE", "value": "bad"}))
	if err != nil || !inj.Applied {
		t.Fatalf("a config that stops the app is still applied: %+v err=%v", inj, err)
	}
	if !strings.Contains(inj.Evidence, "not running") {
		t.Fatal(inj.Evidence)
	}
	if got := b.CheckEnv().BaseURL; got != deadAddr {
		t.Fatalf("a stopped app must not keep a stale address: %s", got)
	}
}

func TestEnvFaultNotAppliedWhenInspectLacksValue(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	ctx := context.Background()
	_ = b.Setup(ctx, scn("img"))
	// the fake reports the env of the last run; make the run drop the override
	orig := b.Exec
	b.Exec = func(c context.Context, a ...string) (string, error) {
		if a[0] == "run" {
			a = []string{"run", "-d", "x"}
		}
		return orig(c, a...)
	}
	inj, err := b.Inject(ctx, envFault(map[string]string{"key": "MODE", "value": "bad"}))
	if err != nil || inj.Applied {
		t.Fatalf("must not claim Applied: %+v err=%v", inj, err)
	}
}

func TestEnvFaultErrorsAndRefusals(t *testing.T) {
	ctx := context.Background()
	f := &fake{}
	b, _ := setup(t, f)
	_ = b.Setup(ctx, scn("img"))
	if _, err := b.Inject(ctx, envFault(map[string]string{"source": "file", "file": "a.yaml", "key": "k", "value": "v"})); err == nil {
		t.Error("source file must stay refused")
	}
	f.failOn = "rm -f"
	if _, err := b.Inject(ctx, envFault(map[string]string{"key": "K", "value": "v"})); err == nil {
		t.Error("docker failure must be an error, not Applied=false")
	}
	if _, err := (&Backend{RunID: rid, Exec: f.exec}).Inject(ctx, envFault(map[string]string{"key": "K", "value": "v"})); err == nil {
		t.Error("inject before setup must fail")
	}
}

func TestResetRestoresBaseConfigurationOnly(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	ctx := context.Background()
	_ = b.Setup(ctx, scn("img"))
	if _, err := b.Inject(ctx, envFault(map[string]string{"key": "MODE", "value": "bad"})); err != nil {
		t.Fatal(err)
	}
	if len(f.env) != 1 {
		t.Fatalf("env=%v", f.env)
	}
	if err := b.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.env) != 0 || !f.running {
		t.Fatalf("reset must recreate from the base spec: env=%v running=%v", f.env, f.running)
	}
}
