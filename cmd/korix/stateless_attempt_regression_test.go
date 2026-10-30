package main

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func fixturePipe() *pipeProc {
	r, w := io.Pipe()
	ar, aw := io.Pipe()
	return &pipeProc{in: aw, out: r, agentIn: ar, agentW: w, done: make(chan struct{})}
}
func TestAttemptFixtureConcurrentDiagnostics(t *testing.T) {
	b := newSyncBuffer(4096)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			b.Write([]byte("x"))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			b.Snapshot()
			b.Tail(7)
		}
	}()
	wg.Wait()
}
func TestAttemptFixtureCleanupErrorLatches(t *testing.T) {
	f := newClientFixture(t)
	a := f.newAttempt(1, fixturePipe(), &exec.Cmd{})
	a.signalProcess = func(context.Context) error { close(a.done); return errors.New("injected signal failure") }
	a.killProcess = func() error { return nil }
	err := a.cleanup(context.Background())
	if err == nil || f.refusal() == nil {
		t.Fatal("cleanup error did not latch", err)
	}
	if a.cleanup(context.Background()) != err {
		t.Fatal("cleanup not idempotent")
	}
}
func TestAttemptFixtureCompletedAttemptNotSignalled(t *testing.T) {
	f := newClientFixture(t)
	a := f.newAttempt(1, fixturePipe(), &exec.Cmd{})
	close(a.done)
	a.signalProcess = func(context.Context) error { t.Fatal("completed attempt signalled"); return nil }
	if err := a.cleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func TestAttemptFixtureLingeringHalts(t *testing.T) {
	f := newClientFixture(t)
	a := f.newAttempt(1, fixturePipe(), &exec.Cmd{})
	a.stderrHeld = true
	close(a.done)
	a.signalProcess = func(context.Context) error { t.Fatal("reaped group signalled"); return nil }
	if a.cleanup(context.Background()) == nil || f.refusal() == nil {
		t.Fatal("inherited stderr did not halt")
	}
}
func TestAttemptFixtureSupervisorTERMFinally(t *testing.T) {
	f := newClientFixture(t)
	cmd := exec.Command("python3", "-u", "-m", "korix_adapter.supervisor", "--timeout", "15", "--", "python3", "-u", "-c", "import time;print('CHILD_READY',flush=True);time.sleep(30)")
	cmd.Dir = "../../agents"
	p := fixturePipe()
	a, err := f.beginProcess(1, p, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if !a.stderr.waitContains("CHILD_READY", 5*time.Second) {
		t.Fatal(a.diagnostics())
	}
	if err = a.cleanup(context.Background()); err != nil {
		t.Fatal(err, a.diagnostics())
	}
	if a.waitCalls.Load() != 1 {
		t.Fatal("wait count", a.waitCalls.Load())
	}
}

func TestAttemptFixtureDelayedCompletionIsAttemptOwned(t *testing.T) {
	f := newClientFixture(t)
	a := f.newAttempt(1, fixturePipe(), nil)
	b := f.newAttempt(2, fixturePipe(), nil)
	ready, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func(owned *clientAttempt) {
		close(ready)
		<-release
		owned.proc.Kill()
		close(owned.done)
		close(finished)
	}(a)
	<-ready
	f.mu.Lock()
	f.active = b
	f.mu.Unlock()
	close(release)
	<-finished
	select {
	case <-b.proc.done:
		t.Fatal("attempt one killed attempt two")
	default:
	}
	select {
	case <-b.done:
		t.Fatal("attempt one closed attempt two")
	default:
	}
	b.proc.Kill()
	a.proc.in.Close()
	b.proc.in.Close()
}
func TestAttemptFixtureUnexpectedStderrReadErrorHalts(t *testing.T) {
	f := newClientFixture(t)
	a := f.newAttempt(1, fixturePipe(), &exec.Cmd{})
	a.stderrReadErr = errors.New("injected read failure")
	close(a.done)
	if a.cleanup(context.Background()) == nil || f.refusal() == nil {
		t.Fatal("reader failure did not halt")
	}
}
func TestAttemptFixtureInheritedStderrBounded(t *testing.T) {
	f := newClientFixture(t)
	f.timing.drain = 30 * time.Millisecond
	// The descendant exits itself within .3s; never signal a remembered pid.
	cmd := exec.Command("python3", "-u", "-c", "import subprocess,sys;subprocess.Popen([sys.executable,'-c','import time;time.sleep(.3)']);print('PARENT_EXIT',file=sys.stderr,flush=True)")
	a, err := f.beginProcess(1, fixturePipe(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	if !a.stderr.waitContains("PARENT_EXIT", 3*time.Second) {
		t.Fatal(a.diagnostics())
	}
	if err = a.awaitExit(context.Background(), time.Second); err != nil {
		t.Fatal(err)
	}
	// Do not register the deliberately failing cleanup result as a fresh test-end failure.
	if err = a.cleanup(context.Background()); err == nil || f.refusal() == nil {
		t.Fatal("inherited stderr accepted")
	}
	time.Sleep(350 * time.Millisecond)
}
