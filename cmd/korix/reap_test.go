package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/runrecovery"
)

func TestAbandonedProcessLockHelper(t *testing.T) {
	dir := os.Getenv("KORIX_TEST_ABANDON_DIR")
	if dir == "" {
		return
	}
	unlock, e := lockRun(dir)
	if e != nil {
		os.Exit(5)
	}
	defer unlock()
	if recordOwner(dir, "run-abandoned-12345678") != nil {
		os.Exit(6)
	}
	if os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte(`{"run":"run-abandoned-12345678","phase":"setup","event":"start"}`+"\n"), 0600) != nil {
		os.Exit(7)
	}
	_ = os.WriteFile(filepath.Join(dir, "ready"), nil, 0600)
	// Keep a timer runnable: select {} can terminate the helper as a runtime
	// deadlock in non-cgo builds, releasing the lock before the parent kills it.
	for {
		time.Sleep(time.Second)
	}
}
func TestKilledControllerReopenPlanCleanupAndEvidence(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestAbandonedProcessLockHelper$")
	cmd.Env = append(os.Environ(), "KORIX_TEST_ABANDON_DIR="+dir)
	var childOutput bytes.Buffer
	cmd.Stdout = &childOutput
	cmd.Stderr = &childOutput
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	exited := make(chan struct{})
	var childErr error
	go func() { childErr = cmd.Wait(); close(exited) }()
	defer func() { _ = cmd.Process.Kill(); <-exited }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		select {
		case <-exited:
			t.Fatalf("lock helper exited before kill: %v\n%s", childErr, childOutput.String())
		default:
		}
		if _, e := os.Stat(filepath.Join(dir, "ready")); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	old := recoveryExec
	defer func() { recoveryExec = old }()
	calls := 0
	alive := true
	id := strings.Repeat("a", 64)
	recoveryExec = func(_ context.Context, a ...string) (string, error) {
		calls++
		if a[0] == "ps" {
			if alive {
				return id, nil
			}
			return "", nil
		}
		if len(a) > 1 && a[1] == "ls" {
			return "", nil
		}
		if len(a) > 1 && a[1] == "inspect" {
			return `{"ID":"` + id + `","Name":"korix-app-run-abandoned-12345678","Labels":{"korix.run":"run-abandoned-12345678","korix.managed":"true","korix.role":"app"}}`, nil
		}
		if a[0] == "rm" {
			alive = false
			return "", nil
		}
		t.Fatal(a)
		return "", nil
	}
	if code, _, _ := do("recover-run", "--out", dir); code != 3 || calls != 0 {
		_ = cmd.Process.Kill()
		<-exited
		t.Fatalf("active run inspected: code=%d daemon_calls=%d child=%v\n%s", code, calls, childErr, childOutput.String())
	}
	_ = cmd.Process.Kill()
	<-exited
	code, out, errw := do("recover-run", "--out", dir)
	if code != 0 {
		t.Fatal(code, out, errw)
	}
	var v struct{ Plan runrecovery.Plan }
	if json.Unmarshal([]byte(out), &v) != nil || v.Plan.SHA256 == "" || !alive {
		t.Fatal(out)
	}
	if code, out, errw = do("recover-run", "--out", dir, "--confirm", v.Plan.SHA256); code != 0 || alive {
		t.Fatal(code, out, errw)
	}
	if _, e := os.Stat(filepath.Join(dir, "result.json")); !os.IsNotExist(e) {
		t.Fatal("recovery synthesized result")
	}
	code, out, errw = do("inspect-run", "--out", dir)
	if code != 0 || !strings.Contains(out, "runtime-recovery.jsonl") || !strings.Contains(out, "selected_resources_absent") || !strings.Contains(out, `"event": "start"`) {
		t.Fatal(code, out, errw)
	}
	journal, e := os.Stat(filepath.Join(dir, "runtime-recovery.jsonl"))
	if e != nil || journal.Mode().Perm() != 0600 {
		t.Fatal(e, journal)
	}
}
func TestRecoveryRefusesMissingOwnerSymlinksAndExistingRunOutput(t *testing.T) {
	old := recoveryExec
	defer func() { recoveryExec = old }()
	recoveryExec = func(context.Context, ...string) (string, error) { t.Fatal("unexpected daemon access"); return "", nil }
	dir := t.TempDir()
	if code, _, _ := do("recover-run", "--out", dir); code != 3 {
		t.Fatal(code)
	}
	outside := filepath.Join(t.TempDir(), "owner")
	os.WriteFile(outside, []byte(`{}`), 0600)
	os.Symlink(outside, filepath.Join(dir, "runtime-owner.json"))
	if code, _, _ := do("recover-run", "--out", dir); code != 3 {
		t.Fatal(code)
	}
	dir = t.TempDir()
	if e := recordOwner(dir, "run-existing-12345678"); e != nil {
		t.Fatal(e)
	}
	if recordOwner(dir, "run-other-12345678") == nil {
		t.Fatal("overwrote owner")
	}
}
func TestNormalRunRecordsOwnerAndCannotReuseEvidenceDirectory(t *testing.T) {
	f := &fakeBackend{}
	useFake(t, f)
	p, dir := writeScenario(t)
	if code, _, errw := do("run", "--out", dir, p); code != 0 {
		t.Fatal(errw)
	}
	raw, e := os.ReadFile(filepath.Join(dir, "runtime-owner.json"))
	if e != nil {
		t.Fatal(e)
	}
	var owner runrecovery.Owner
	if json.Unmarshal(raw, &owner) != nil || owner.APIVersion != runrecovery.Version || owner.RunID == "" {
		t.Fatal(string(raw))
	}
	before, _ := os.ReadFile(filepath.Join(dir, "ledger.jsonl"))
	if code, _, _ := do("run", "--out", dir, p); code != 3 {
		t.Fatal(code)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "ledger.jsonl"))
	if string(before) != string(after) {
		t.Fatal("reused ledger")
	}
}
