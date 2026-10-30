package agenthost_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/agenthost"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/gateway"
)

// fakeProc is the controller's end of a pipe pair; agent is the other end.
type fakeProc struct {
	ctlIn   io.WriteCloser // controller writes responses here
	ctlOut  io.Reader      // controller reads requests here
	done    chan struct{}
	once    sync.Once
	stderr  string
	agentIn io.Reader
	agentW  io.WriteCloser
}

func newFakeProc() *fakeProc {
	reqR, reqW := io.Pipe() // agent -> controller
	resR, resW := io.Pipe() // controller -> agent
	return &fakeProc{ctlIn: resW, ctlOut: reqR, agentIn: resR, agentW: reqW, done: make(chan struct{})}
}
func (p *fakeProc) Stdin() io.WriteCloser { return p.ctlIn }
func (p *fakeProc) Stdout() io.Reader     { return p.ctlOut }
func (p *fakeProc) Kill()                 { p.kill() }
func (p *fakeProc) Wait() error           { <-p.done; return nil }
func (p *fakeProc) ExitCode() int         { return 0 }
func (p *fakeProc) Stderr() string        { return p.stderr }
func (p *fakeProc) kill()                 { p.once.Do(func() { p.agentW.Close(); close(p.done) }) }

type streamRig struct {
	*rig
	proc  *fakeProc
	args  []string
	execs []string
}

func newStreamRig(t *testing.T, agent func(in *bufio.Scanner, out io.Writer)) *streamRig {
	t.Helper()
	r := newRig(t, loopback{}, nil)
	sr := &streamRig{rig: r, proc: newFakeProc()}
	spec := dockercli.AgentSpec{Name: "korix-agent-run-12345678", Image: "agent:1", RunID: "run-12345678",
		Env: map[string]string{"KORIX_TASK": r.s.Agent.AgentTask()}}
	sh := &agenthost.StreamHost{
		Server: r.host.Server, Spec: spec, StopTimeout: time.Second,
		Start: func(ctx context.Context, args ...string) (dockercli.Proc, error) {
			sr.args = args
			go func() {
				agent(bufio.NewScanner(sr.proc.agentIn), sr.proc.agentW)
			}()
			return sr.proc, nil
		},
		Exec: func(ctx context.Context, args ...string) (string, error) {
			sr.execs = append(sr.execs, strings.Join(args, " "))
			sr.proc.kill()
			return "", nil
		},
	}
	sr.rig.hostStream = sh
	return sr
}

func ask(in *bufio.Scanner, out io.Writer, tool string, args map[string]string) gateway.Response {
	b, _ := json.Marshal(gateway.Request{Tool: tool, Args: args})
	out.Write(append(b, '\n'))
	var r gateway.Response
	if in.Scan() {
		_ = json.Unmarshal(in.Bytes(), &r)
	}
	return r
}

func TestStreamAgentRepairsTheAppOverItsPipe(t *testing.T) {
	var seen string
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		seen = ask(in, out, "get_env", nil).Output
		ask(in, out, "set_env", map[string]string{"key": "APP_MODE", "value": "ok"})
		ask(in, out, "submit", nil)
	})
	res, err, _ := sr.runStream(t)
	if err != nil || !res.Passed || !res.Scored {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !strings.Contains(seen, "APP_MODE=broken") || strings.Contains(seen, "pw-secret-1") {
		t.Errorf("agent view:\n%s", seen)
	}
	j := strings.Join(sr.args, " ")
	for _, want := range []string{"run -i ", "--network none", "--read-only", "--cap-drop ALL"} {
		if !strings.Contains(j, want) {
			t.Errorf("missing %q in %s", want, j)
		}
	}
	if strings.Contains(j, " -d ") || strings.Contains(j, "TOKEN") {
		t.Errorf("stream agent must be attached and tokenless: %s", j)
	}
	if len(sr.execs) == 0 || !strings.HasPrefix(sr.execs[0], "rm -f korix-agent-run-12345678") {
		t.Errorf("agent container not removed: %v", sr.execs)
	}
}

func TestStreamAgentClosingWithoutSubmitIsAnAgentFailure(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		ask(in, out, "get_env", nil)
		sr0 := out.(io.WriteCloser)
		sr0.Close()
	})
	res, _, _ := sr.runStream(t)
	if res.Class != failure.Agent || res.Reason != "agent_exited_without_submit" || !res.Scored {
		t.Fatalf("%+v", res)
	}
}

func TestStreamAgentThatHangsTimesOutAndIsRemoved(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) { in.Scan() })
	res, _, _ := sr.runStream(t)
	if res.Class != failure.Agent || res.Reason != "agent_timeout" {
		t.Fatalf("%+v", res)
	}
	if len(sr.execs) == 0 {
		t.Error("agent container not removed after timeout")
	}
}

func TestStreamRefusesALineThatIsTooLong(t *testing.T) {
	sr := newStreamRig(t, func(in *bufio.Scanner, out io.Writer) {
		out.Write([]byte(`{"tool":"get_env","args":{"x":"` + strings.Repeat("a", 1<<20) + `"}}` + "\n"))
		in.Scan()
	})
	res, _, _ := sr.runStream(t)
	if res.Passed || res.Class != failure.Agent {
		t.Fatalf("%+v", res)
	}
}
