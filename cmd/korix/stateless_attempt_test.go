package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	osexec "os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Offline fixture support for the stateless CLI tests. Every client attempt owns
// its fake-pipe process, exec.Cmd, completion channel, wait result and stderr
// buffer. Nothing here is shared with, or reassigned by, the next attempt.

// killpgHelperScript is the unchanged fixture helper: it signals only the
// process group whose id is the attempt's own client pid (the client calls
// os.setsid first). Only ProcessLookupError is tolerated; every other
// exception, including EPERM, exits non-zero and is a cleanup failure.
const killpgHelperScript = "import os,signal,sys;\ntry:os.killpg(int(sys.argv[1]),signal.SIGTERM)\nexcept ProcessLookupError:pass"

type attemptTiming struct {
	waitDelay time.Duration // bounds exec's stdin/stdout copy goroutines after exit
	drain     time.Duration // how long stderr may stay open after the client exited
	graceful  time.Duration // wait for exit after the group signal
	forced    time.Duration // wait for exit after a direct kill
	helper    time.Duration // deadline of the group-signal helper
}

func defaultAttemptTiming() attemptTiming {
	return attemptTiming{waitDelay: 2 * time.Second, drain: 2 * time.Second, graceful: 8 * time.Second, forced: 2 * time.Second, helper: 5 * time.Second}
}

// syncBuffer is a bounded io.Writer whose contents can be snapshotted while a
// writer is still active. Write never fails or blocks, so it cannot stall a
// copying goroutine; bytes past the limit are counted and dropped.
type syncBuffer struct {
	mu      sync.Mutex
	limit   int
	data    []byte
	dropped int
	changed chan struct{}
}

func newSyncBuffer(limit int) *syncBuffer {
	return &syncBuffer{limit: limit, changed: make(chan struct{}, 1)}
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	room := s.limit - len(s.data)
	if room > len(p) {
		room = len(p)
	}
	if room < 0 {
		room = 0
	}
	s.data = append(s.data, p[:room]...)
	s.dropped += len(p) - room
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
	return len(p), nil
}

func (s *syncBuffer) Snapshot() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := string(s.data)
	if s.dropped > 0 {
		out += fmt.Sprintf("\n[%d further bytes dropped]", s.dropped)
	}
	return out
}

// Tail returns at most the last n bytes of the retained output.
func (s *syncBuffer) Tail(n int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.data
	prefix := ""
	if len(d) > n {
		d, prefix = d[len(d)-n:], "...[earlier output omitted]"
	}
	out := prefix + string(d)
	if s.dropped > 0 {
		out += fmt.Sprintf("\n[%d further bytes dropped]", s.dropped)
	}
	return out
}

// waitContains is the event-driven handshake used by tests: it returns once the
// output contains sub, or false when the timeout elapses first.
func (s *syncBuffer) waitContains(sub string, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		if strings.Contains(s.Snapshot(), sub) {
			return true
		}
		select {
		case <-s.changed:
		case <-deadline.C:
			return strings.Contains(s.Snapshot(), sub)
		}
	}
}

type clientAttempt struct {
	n            int
	proc         *pipeProc
	cmd          *osexec.Cmd // nil for a scripted in-process agent
	pid          int
	stderr       *syncBuffer
	timing       attemptTiming
	helperScript string
	halt         func(error)

	stderrR   *os.File
	stderrEOF chan struct{} // closed when the stderr copy has ended
	done      chan struct{} // closed once Wait returned and the stderr drain settled

	// Written by the wait goroutine strictly before done is closed and read
	// only after <-done.
	waitErr    error
	stderrHeld bool

	waitCalls  atomic.Int32
	helperRuns atomic.Int32

	// Seams for tests; the defaults signal the attempt's own group / child.
	signalGroup func(context.Context) error
	killProcess func() error

	cleanupOnce sync.Once
	cleanupErr  error
	cleanupNote atomic.Pointer[string]
}

type clientFixture struct {
	t            testing.TB
	timing       attemptTiming
	helperScript string

	mu       sync.Mutex
	attempts []*clientAttempt
	active   *clientAttempt
	halted   error
}

func newClientFixture(t testing.TB) *clientFixture {
	return &clientFixture{t: t, timing: defaultAttemptTiming(), helperScript: killpgHelperScript}
}

func (f *clientFixture) refusal() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.halted != nil {
		return fmt.Errorf("refusing further attempts: an earlier attempt's exit was not established: %w", f.halted)
	}
	return nil
}

func (f *clientFixture) haltAttempts(err error) {
	f.mu.Lock()
	if f.halted == nil {
		f.halted = err
	}
	f.mu.Unlock()
}

func (f *clientFixture) current() *clientAttempt {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active
}

func (f *clientFixture) newAttempt(n int, proc *pipeProc, cmd *osexec.Cmd) *clientAttempt {
	a := &clientAttempt{n: n, proc: proc, cmd: cmd, stderr: newSyncBuffer(64 << 10), timing: f.timing, helperScript: f.helperScript, halt: f.haltAttempts, done: make(chan struct{})}
	a.signalGroup = a.defaultSignalGroup
	a.killProcess = a.defaultKillProcess
	return a
}

func (f *clientFixture) register(a *clientAttempt) {
	f.mu.Lock()
	f.attempts = append(f.attempts, a)
	f.active = a
	f.mu.Unlock()
	f.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err, first := a.cleanupFirst(ctx); first && err != nil {
			f.t.Errorf("attempt %d cleanup at test end: %v", a.n, err)
		}
	})
}

// beginPlain registers a scripted agent that has no OS process.
func (f *clientFixture) beginPlain(n int, proc *pipeProc) (*clientAttempt, error) {
	if err := f.refusal(); err != nil {
		return nil, err
	}
	a := f.newAttempt(n, proc, nil)
	f.register(a)
	return a, nil
}

// beginProcess starts cmd as attempt n. Stderr is an attempt-owned pipe that is
// drained into the attempt's bounded buffer. cmd.Wait is called exactly once, by
// this attempt's own goroutine.
func (f *clientFixture) beginProcess(n int, proc *pipeProc, cmd *osexec.Cmd) (*clientAttempt, error) {
	if err := f.refusal(); err != nil {
		return nil, err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = pw
	cmd.WaitDelay = f.timing.waitDelay
	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return nil, err
	}
	_ = pw.Close() // only the client and its descendants hold the write end now
	a := f.newAttempt(n, proc, cmd)
	a.pid = cmd.Process.Pid
	a.stderrR = pr
	a.stderrEOF = make(chan struct{})
	go a.copyStderr()
	go a.wait()
	f.register(a)
	return a, nil
}

func (f *clientFixture) diagnostics() string {
	f.mu.Lock()
	attempts := append([]*clientAttempt(nil), f.attempts...)
	halted := f.halted
	f.mu.Unlock()
	if len(attempts) == 0 {
		return "  (no client attempt was started)"
	}
	var b strings.Builder
	for _, a := range attempts {
		b.WriteString(a.diagnostics())
		b.WriteByte('\n')
	}
	if halted != nil {
		fmt.Fprintf(&b, "  further attempts halted: %v\n", halted)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (a *clientAttempt) copyStderr() {
	buf := make([]byte, 4096)
	for {
		n, err := a.stderrR.Read(buf)
		if n > 0 {
			_, _ = a.stderr.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	_ = a.stderrR.Close()
	close(a.stderrEOF)
}

func (a *clientAttempt) wait() {
	a.waitCalls.Add(1)
	a.waitErr = a.cmd.Wait()
	// Closing the fake pipe tells the host this client is gone. Wait has
	// finished the stdout copy, so no client output is lost by this.
	a.proc.Kill()
	drain := time.NewTimer(a.timing.drain)
	defer drain.Stop()
	select {
	case <-a.stderrEOF:
	case <-drain.C:
		a.stderrHeld = true
		_ = a.stderrR.Close()
		<-a.stderrEOF
	}
	close(a.done)
}

// lingering reports, after done, that something outlived the client and still
// holds one of its pipes. Only valid after <-a.done.
func (a *clientAttempt) lingering() bool {
	return a.stderrHeld || errors.Is(a.waitErr, osexec.ErrWaitDelay)
}

func (a *clientAttempt) awaitExit(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-a.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("attempt %d: waiting for exit abandoned: %w", a.n, ctx.Err())
	case <-t.C:
		return fmt.Errorf("attempt %d did not exit within %v", a.n, d)
	}
}

func (a *clientAttempt) defaultKillProcess() error {
	if err := a.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

// defaultSignalGroup runs the unchanged killpg helper against this attempt's own
// client pid, capturing bounded stdout/stderr so a failing helper's exception,
// errno and traceback reach the log. A non-zero helper exit is always an error.
func (a *clientAttempt) defaultSignalGroup(ctx context.Context) error {
	a.helperRuns.Add(1)
	hctx, cancel := context.WithTimeout(ctx, a.timing.helper)
	defer cancel()
	helper := osexec.CommandContext(hctx, "python3", "-c", a.helperScript, fmt.Sprint(a.pid))
	stdout, stderr := newSyncBuffer(4096), newSyncBuffer(4096)
	helper.Stdout, helper.Stderr = stdout, stderr
	helper.WaitDelay = time.Second
	if err := helper.Run(); err != nil {
		return fmt.Errorf("attempt %d process-group signal helper (pid %d) failed: %w; helper stdout %q; helper stderr %q", a.n, a.pid, err, stdout.Snapshot(), stderr.Snapshot())
	}
	return nil
}

// cleanup is idempotent: the first caller does the work, later and concurrent
// callers get the same retained result.
func (a *clientAttempt) cleanup(ctx context.Context) error {
	err, _ := a.cleanupFirst(ctx)
	return err
}

func (a *clientAttempt) cleanupFirst(ctx context.Context) (err error, first bool) {
	a.cleanupOnce.Do(func() {
		first = true
		a.cleanupErr = a.doCleanup(ctx)
		note := "ok"
		if a.cleanupErr != nil {
			note = a.cleanupErr.Error()
		}
		a.cleanupNote.Store(&note)
	})
	return a.cleanupErr, first
}

func (a *clientAttempt) doCleanup(ctx context.Context) error {
	// Close the fake stdout first: child diagnostics can otherwise block the
	// copy after the controller stops serving.
	a.proc.Kill()
	if a.cmd == nil {
		return nil
	}
	_ = a.proc.in.Close() // lets exec's stdin copy end
	var errs []error
	// An attempt whose exit is already established is not signalled again (its
	// pid may have been reaped), unless something still holds its pipes.
	needSignal := true
	select {
	case <-a.done:
		needSignal = a.lingering()
	default:
	}
	exited := false
	if !needSignal {
		exited = true
	} else if err := a.signalGroup(ctx); err != nil {
		errs = append(errs, err)
	} else if err := a.awaitExit(ctx, a.timing.graceful); err != nil {
		errs = append(errs, err)
	} else {
		exited = true
	}
	if !exited {
		// The group signal failed or was not honoured. End this attempt's own
		// child directly and wait a bounded time, independent of ctx.
		if err := a.killProcess(); err != nil {
			errs = append(errs, fmt.Errorf("attempt %d direct kill: %w", a.n, err))
		}
		if err := a.awaitExit(context.Background(), a.timing.forced); err != nil {
			err = fmt.Errorf("attempt %d exit not established: %w", a.n, err)
			errs = append(errs, err)
			a.halt(err)
		} else {
			exited = true
		}
	}
	if exited {
		if a.stderrHeld {
			errs = append(errs, fmt.Errorf("attempt %d: stderr pipe still held %v after the client exited by an inheriting process; client output may be incomplete", a.n, a.timing.drain))
		}
		if errors.Is(a.waitErr, osexec.ErrWaitDelay) {
			errs = append(errs, fmt.Errorf("attempt %d: %w", a.n, a.waitErr))
		}
	}
	return errors.Join(errs...)
}

func (a *clientAttempt) diagnostics() string {
	if a.cmd == nil {
		return fmt.Sprintf("  attempt %d: scripted in-process agent (no client process)", a.n)
	}
	state := "still running"
	select {
	case <-a.done:
		state = fmt.Sprintf("exited (wait=%v, stderr held=%v)", a.waitErr, a.stderrHeld)
	default:
	}
	cleanup := "not run"
	if note := a.cleanupNote.Load(); note != nil {
		cleanup = *note
	}
	return fmt.Sprintf("  attempt %d pid %d: %s\n    cleanup: %s\n    stderr tail: %q", a.n, a.pid, state, cleanup, a.stderr.Tail(4096))
}
