//go:build dockerlive

package dockerbackend

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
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

// Config fault against real Docker with a fixture whose behavior depends on
// the setting (test/docker-smoke/configfixture; the original fixture is
// untouched). Flow: healthy baseline, a bad setting confirmed independently
// with a raw docker inspect, an observable app failure from the checks, a
// Reset to the base configuration, then healthy on the current address.
// Reset restores configuration only; this makes no isolation claim.
func liveConfigBackend(t *testing.T) (*Backend, *scenario.Scenario, []scenario.Check) {
	t.Helper()
	rid := fmt.Sprintf("live-%d", time.Now().UnixNano())
	b := &Backend{RunID: rid, ProjectDir: "../..", Exec: dockercli.OSExec}
	t.Cleanup(func() {
		if err := b.Teardown(context.Background()); err != nil {
			t.Errorf("teardown: %v", err)
		}
	})
	s := &scenario.Scenario{App: scenario.App{
		Build:  &scenario.Build{Context: "test/docker-smoke/configfixture", Port: 8080},
		Health: scenario.Health{Path: "/", Within: scenario.Duration{Duration: 20 * time.Second}},
	}}
	cs := []scenario.Check{{ID: "home", Type: scenario.CheckHTTP, Path: "/", Status: 200}}
	return b, s, cs
}

func liveEval(ctx context.Context, b *Backend, cs []scenario.Check) *checks.Verdict {
	v := checks.Evaluate(ctx, b.CheckEnv(), cs)
	return &v
}

func TestLiveConfigFaultBrokenThenRestored(t *testing.T) {
	ctx := context.Background()
	b, s, cs := liveConfigBackend(t)
	if err := b.Setup(ctx, s); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("healthy: %v", err)
	}
	if v := liveEval(ctx, b, cs); !v.Passed {
		t.Fatalf("baseline must pass: %+v", v)
	}
	inj, err := b.Inject(ctx, scenario.Fault{ID: "c", Type: scenario.FaultConfigFailure, Params: map[string]string{"key": "KORIX_FIXTURE_MODE", "value": "broken"}})
	if err != nil || !inj.Applied {
		t.Fatalf("inject: %+v %v", inj, err)
	}
	t.Logf("evidence: %s", inj.Evidence)
	// Independent confirmation, not through the backend.
	raw, err := dockercli.OSExec(ctx, "inspect", "korix-app-"+b.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := dockercli.EnvEquals(raw, "KORIX_FIXTURE_MODE", "broken"); err != nil || !ok {
		t.Fatalf("raw inspect does not show the bad setting: ok=%v err=%v", ok, err)
	}
	v := liveEval(ctx, b, cs)
	t.Logf("verdict after fault: passed=%v results=%+v", v.Passed, v.Results)
	if v.Passed || v.Results[0].Reason != "wrong_status" || len(v.Infra) != 0 {
		t.Fatalf("expected the running app to fail with 404 as an app result: %+v", v)
	}
	if err := b.Reset(ctx); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("not healthy after reset on %s: %v", b.CheckEnv().BaseURL, err)
	}
	if v := liveEval(ctx, b, cs); !v.Passed {
		t.Fatalf("after reset: %+v", v)
	}
	if code, out, err := b.CheckEnv().Exec(ctx, `test -z "$KORIX_FIXTURE_MODE"`); err != nil || code != 0 {
		t.Fatalf("setting should be gone after reset: code=%d out=%q err=%v", code, out, err)
	}
}

func TestLiveConfigFaultThatStopsTheApp(t *testing.T) {
	ctx := context.Background()
	b, s, cs := liveConfigBackend(t)
	if err := b.Setup(ctx, s); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("healthy: %v", err)
	}
	inj, err := b.Inject(ctx, scenario.Fault{ID: "c", Type: scenario.FaultConfigFailure, Params: map[string]string{"key": "KORIX_FIXTURE_MODE", "value": "exit"}})
	if err != nil || !inj.Applied {
		t.Fatalf("a config that stops the app is still applied: %+v %v", inj, err)
	}
	t.Logf("evidence: %s", inj.Evidence)
	// The app may still be starting up or already exited; wait for the state.
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, stopped, err := b.stoppedHook(ctx); err == nil && stopped {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("container never reached the stopped state")
		}
		time.Sleep(200 * time.Millisecond)
	}
	v := liveEval(ctx, b, cs)
	t.Logf("verdict: passed=%v results=%+v", v.Passed, v.Results)
	if v.Passed || v.Results[0].Reason != checks.ReasonNotRunning || len(v.Infra) != 0 {
		t.Fatalf("a stopped app must fail as an app result: %+v", v)
	}
	if err := b.Reset(ctx); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("not healthy after reset: %v", err)
	}
	if v := liveEval(ctx, b, cs); !v.Passed {
		t.Fatalf("after reset: %+v", v)
	}
}

// The shipped examples/resilience.yaml, loaded from disk and run through the
// same backend constructor the CLI uses (NewOS), so this cannot pass with a
// more permissive setup than `korix run`. Regression for a real failure: the
// official nginx image exits at start with a read-only root unless its write
// paths are declared (app.writable_paths). Pulls nginx:1.27 on first use.
func TestLiveBackendStartsShippedResilienceExample(t *testing.T) {
	s, err := scenario.Load("../../examples/resilience.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	b := NewOS(fmt.Sprintf("live-%d", time.Now().UnixNano()), "../..")
	ctx := context.Background()
	t.Cleanup(func() {
		if err := b.Teardown(ctx); err != nil {
			t.Errorf("teardown: %v", err)
		}
	})
	if err := b.Setup(ctx, s); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := b.WaitHealthy(ctx, s); err != nil {
		t.Fatalf("healthy: %v", err)
	}
}
