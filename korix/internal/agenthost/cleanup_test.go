package agenthost_test

import (
	"bufio"
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/dockercli"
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

func TestStreamWaitsForDaemonCreationBeforeServingAnyTool(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		ask(in, out, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
		ask(in, out, "submit", nil)
	})
	host := sr.rig.hostStream.(*agenthost.StreamHost)
	host.Spec.Image = "sha256:" + strings.Repeat("a", 64)
	probes := 0
	host.Exec = func(_ context.Context, args ...string) (string, error) {
		if args[0] == "container" {
			probes++
			sr.app.mu.Lock()
			before := sr.app.env["APP_MODE"]
			sr.app.mu.Unlock()
			if before != "broken" {
				t.Error("tool served before immutable identity observation")
			}
			if probes < 3 {
				return "", &dockercli.ExitError{Code: 1, Stderr: "Error response from daemon: No such container: fixture"}
			}
			return host.Spec.Image, nil
		}
		sr.proc.kill()
		return "", nil
	}
	res, err, _ := sr.runStream(t)
	if err != nil || !res.Passed || !res.Scored || probes != 3 {
		t.Fatal(res, err, probes)
	}
}
