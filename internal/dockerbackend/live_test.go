//go:build dockerlive

package dockerbackend

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Live check: drives Backend against a REAL Docker daemon with the synthetic
// fixture in test/docker-smoke/fixture. Excluded from `make check`; run with
// `make docker-live` (see Makefile). This is a backend-vs-Docker check, not a
// full `korix run` E2E: there is no agent and no scenario file in the loop.
func TestLiveBackendProcessKill(t *testing.T) {
	rid := fmt.Sprintf("live-%d", time.Now().UnixNano())
	b := &Backend{RunID: rid, ProjectDir: "../..", Exec: dockercli.OSExec}
	ctx := context.Background()
	t.Cleanup(func() {
		if err := b.Teardown(ctx); err != nil {
			t.Errorf("teardown: %v", err)
		}
	})
	s := &scenario.Scenario{App: scenario.App{
		Build:  &scenario.Build{Context: "test/docker-smoke/fixture", Port: 8080},
		Health: scenario.Health{Path: "/", Within: scenario.Duration{Duration: 20 * time.Second}},
	}}
	if err := b.Setup(ctx, s); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("healthy: %v", err)
	}
	inj, err := b.Inject(ctx, scenario.Fault{ID: "k", Type: scenario.FaultProcessKill, Params: map[string]string{"mode": "crash"}})
	if err != nil || !inj.Applied {
		t.Fatalf("inject: %+v %v", inj, err)
	}
	t.Logf("injection evidence: %s", inj.Evidence)
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Get(b.CheckEnv().BaseURL + "/")
	if err == nil {
		resp.Body.Close()
		t.Fatalf("app still answering after kill (status %d)", resp.StatusCode)
	}
	// Evidence capture: what does a real daemon do for `docker exec` against
	// the now-stopped container? Logged, then the backend's classification is
	// asserted: a dead app is an app-state result, not an infrastructure error.
	_, rawErr := dockercli.OSExec(ctx, "exec", "korix-app-"+rid, "sh", "-c", "true")
	if code, ok := dockercli.ExitCode(rawErr); ok {
		t.Logf("raw docker exec on stopped container: exit=%d daemonError=%v err=%v", code, dockercli.IsDaemonError(rawErr), rawErr)
	} else {
		t.Logf("raw docker exec on stopped container: no exit code; err=%v", rawErr)
	}
	code, out, err := b.CheckEnv().Exec(ctx, "true")
	t.Logf("backend exec check on stopped container: code=%d out=%q err=%v", code, out, err)
	if err != nil || code == 0 {
		t.Fatalf("a stopped app must fail its command check as an app result, not infra or pass: code=%d err=%v", code, err)
	}
}

// Graceful mode against the fixture (its entrypoint traps TERM). Logs the
// measured evidence; asserts only that the container is confirmed stopped.
// It does not assert whether the app exited by itself or was force-killed.
func TestLiveBackendGracefulStop(t *testing.T) {
	rid := fmt.Sprintf("live-%d", time.Now().UnixNano())
	b := &Backend{RunID: rid, ProjectDir: "../..", Exec: dockercli.OSExec}
	ctx := context.Background()
	t.Cleanup(func() {
		if err := b.Teardown(ctx); err != nil {
			t.Errorf("teardown: %v", err)
		}
	})
	s := &scenario.Scenario{App: scenario.App{
		Build:  &scenario.Build{Context: "test/docker-smoke/fixture", Port: 8080},
		Health: scenario.Health{Path: "/", Within: scenario.Duration{Duration: 20 * time.Second}},
	}}
	if err := b.Setup(ctx, s); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("healthy: %v", err)
	}
	inj, err := b.Inject(ctx, scenario.Fault{ID: "g", Type: scenario.FaultProcessKill, Params: map[string]string{"mode": "graceful", "grace": "5s"}})
	t.Logf("graceful evidence: %s", inj.Evidence)
	if err != nil || !inj.Applied {
		t.Fatalf("inject: %+v %v", inj, err)
	}
}

// env config_failure and Reset against real Docker. The fixture ignores the
// variable, so this proves the mechanics only: the recreated container really
// has the variable, the refreshed address answers, evidence omits the value,
// and Reset returns to the base configuration. It does not prove an app
// misbehaves from a bad setting, and it does not show fresh-state isolation.
func TestLiveBackendEnvFaultAndReset(t *testing.T) {
	rid := fmt.Sprintf("live-%d", time.Now().UnixNano())
	b := &Backend{RunID: rid, ProjectDir: "../..", Exec: dockercli.OSExec}
	ctx := context.Background()
	t.Cleanup(func() {
		if err := b.Teardown(ctx); err != nil {
			t.Errorf("teardown: %v", err)
		}
	})
	s := &scenario.Scenario{App: scenario.App{
		Build:  &scenario.Build{Context: "test/docker-smoke/fixture", Port: 8080},
		Health: scenario.Health{Path: "/", Within: scenario.Duration{Duration: 20 * time.Second}},
	}}
	if err := b.Setup(ctx, s); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("healthy: %v", err)
	}
	before := b.CheckEnv().BaseURL
	const val = "korix-sentinel-value"
	inj, err := b.Inject(ctx, scenario.Fault{ID: "e", Type: scenario.FaultConfigFailure, Params: map[string]string{"key": "KORIX_TEST_SETTING", "value": val}})
	if err != nil || !inj.Applied {
		t.Fatalf("inject: %+v %v", inj, err)
	}
	t.Logf("env fault evidence: %s", inj.Evidence)
	if strings.Contains(inj.Evidence, val) {
		t.Fatal("evidence leaks the value")
	}
	after := b.CheckEnv().BaseURL
	t.Logf("address before=%s after=%s", before, after)
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("recreated app should answer at the refreshed address: %v", err)
	}
	if code, out, err := b.CheckEnv().Exec(ctx, `test "$KORIX_TEST_SETTING" = `+val); err != nil || code != 0 {
		t.Fatalf("variable not visible inside the container: code=%d out=%q err=%v", code, out, err)
	}
	if err := b.Reset(ctx); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("after reset: %v", err)
	}
	if code, _, err := b.CheckEnv().Exec(ctx, `test -z "$KORIX_TEST_SETTING"`); err != nil || code != 0 {
		t.Fatalf("variable should be gone after reset: code=%d err=%v", code, err)
	}
}
