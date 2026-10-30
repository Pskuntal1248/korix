package agenthost_test

import (
	"bufio"
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/failure"
	"io"
	"strings"
	"testing"
	"time"
)

func TestSubmittedStreamCannotPassWithUnverifiedAgentCleanup(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		ask(in, out, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
		ask(in, out, "submit", nil)
	})
	host := sr.rig.hostStream.(*agenthost.StreamHost)
	host.Exec = func(context.Context, ...string) (string, error) {
		sr.proc.kill()
		return "", errors.New("daemon refused removal")
	}
	res, err, _ := sr.runStream(t)
	if err == nil || res.Passed || res.Scored || res.Class != failure.Environment || res.Reason != "agent_cleanup_unverified" {
		t.Fatal(res, err)
	}
}
func TestIncompleteStreamHostRefusesInsteadOfPanic(t *testing.T) {
	h := &agenthost.StreamHost{}
	if err := h.Run(context.Background()); failure.ClassOf(err) != failure.Environment {
		t.Fatal(err)
	}
}

func TestStreamChannelCleanupTimeoutCannotBecomePass(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		ask(in, out, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
		ask(in, out, "submit", nil)
	})
	host := sr.rig.hostStream.(*agenthost.StreamHost)
	host.StopTimeout = 10 * time.Millisecond
	// Return success without ending the fake docker process. The later Kill
	// fallback ends it, but uncertainty in normal cleanup must still fail closed.
	host.Exec = func(context.Context, ...string) (string, error) { return "", nil }
	res, err, _ := sr.runStream(t)
	if err == nil || res.Passed || res.Scored || res.Class != failure.Environment || res.Reason != "agent_cleanup_unverified" {
		t.Fatal(res, err)
	}
}

func TestImmutableAgentImageVerifiedBeforeFirstTool(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		ask(in, out, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
		ask(in, out, "submit", nil)
	})
	host := sr.rig.hostStream.(*agenthost.StreamHost)
	host.Spec.Image = "sha256:" + strings.Repeat("a", 64)
	inspected := false
	host.Exec = func(_ context.Context, args ...string) (string, error) {
		if args[0] == "container" {
			inspected = true
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		sr.proc.kill()
		return "", nil
	}
	res, err, _ := sr.runStream(t)
	if err == nil || !inspected || res.Passed || res.Scored || res.Reason != "agent_image_unverified" {
		t.Fatal(res, err, inspected)
	}
	sr.app.mu.Lock()
	defer sr.app.mu.Unlock()
	if sr.app.env["APP_MODE"] != "broken" {
		t.Fatal("tools served before image verification")
	}
}

// The container is started by a background `docker run`, so it may not be
// inspectable yet when the image check runs (Docker Desktop for Mac needs about
// 200 ms). Failed lookups are retried; the right ID is then accepted and tools
// are served.
func TestImmutableAgentImageLookupRetriedUntilContainerExists(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		ask(in, out, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
		ask(in, out, "submit", nil)
	})
	host := sr.rig.hostStream.(*agenthost.StreamHost)
	want := "sha256:" + strings.Repeat("a", 64)
	host.Spec.Image = want
	host.ImageVerifyWait = 5 * time.Second
	lookups := 0
	host.Exec = func(_ context.Context, args ...string) (string, error) {
		if args[0] == "container" {
			lookups++
			if lookups < 4 {
				return "", errors.New("Error response from daemon: No such container")
			}
			return want + "\n", nil
		}
		return "", nil
	}
	res, err, _ := sr.runStream(t)
	if lookups != 4 {
		t.Fatalf("expected 3 failed lookups then one success, got %d lookups", lookups)
	}
	if res.Reason == "agent_image_unverified" {
		t.Fatal(res, err)
	}
	sr.app.mu.Lock()
	defer sr.app.mu.Unlock()
	if sr.app.env["APP_MODE"] != "ok" {
		t.Fatal("tools not served after the image was verified")
	}
}

// A lookup that never succeeds still fails closed, inside the bound, and no
// tool is served.
func TestImmutableAgentImageLookupFailsClosedAfterWait(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		ask(in, out, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
		ask(in, out, "submit", nil)
	})
	host := sr.rig.hostStream.(*agenthost.StreamHost)
	host.Spec.Image = "sha256:" + strings.Repeat("a", 64)
	host.ImageVerifyWait = 200 * time.Millisecond
	host.Exec = func(_ context.Context, args ...string) (string, error) {
		if args[0] == "container" {
			return "", errors.New("Error response from daemon: No such container")
		}
		sr.proc.kill()
		return "", nil
	}
	started := time.Now()
	res, err, _ := sr.runStream(t)
	if err == nil || res.Passed || res.Scored || res.Reason != "agent_image_unverified" {
		t.Fatal(res, err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatal("lookup retry exceeded its bound")
	}
	sr.app.mu.Lock()
	defer sr.app.mu.Unlock()
	if sr.app.env["APP_MODE"] != "broken" {
		t.Fatal("tools served before image verification")
	}
}
