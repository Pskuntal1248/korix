package dockercli

import (
	"context"
	"io"
	"os/exec"
	"sync"
)

// Proc is a running `docker run -i` whose stdin and stdout are the channel to
// the container's main process.
type Proc interface {
	Stdin() io.WriteCloser
	Stdout() io.Reader
	// Wait returns when the docker process ends. A non-zero exit is not an
	// error here; it is reported through ExitCode.
	Wait() error
	// Kill ends the docker client process. It does not remove the container.
	Kill()
	ExitCode() int
	// Stderr is the last bytes the container wrote to stderr. Local
	// diagnostics only: it can contain anything the agent printed.
	Stderr() string
}

// Starter launches docker with args as a Proc. OSStart is the real one.
type Starter func(ctx context.Context, args ...string) (Proc, error)

const stderrKeep = 4096

type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > stderrKeep {
		t.buf = t.buf[len(t.buf)-stderrKeep:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

type osProc struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  io.Reader
	errt *tail
}

// OSStart runs the real docker binary with no shell.
func OSStart(ctx context.Context, args ...string) (Proc, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	t := &tail{}
	cmd.Stderr = t
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &osProc{cmd: cmd, in: in, out: out, errt: t}, nil
}

func (p *osProc) Stdin() io.WriteCloser { return p.in }
func (p *osProc) Stdout() io.Reader     { return p.out }
func (p *osProc) Wait() error {
	err := p.cmd.Wait()
	if _, ok := err.(*exec.ExitError); ok {
		return nil
	}
	return err
}
func (p *osProc) Kill() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}
func (p *osProc) ExitCode() int  { return p.cmd.ProcessState.ExitCode() }
func (p *osProc) Stderr() string { return p.errt.String() }
