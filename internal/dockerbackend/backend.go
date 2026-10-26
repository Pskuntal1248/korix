// Package dockerbackend is the first runner.Backend: one container from an
// image or a build context, process_kill as the only fault recipe. Compose,
// network and resource faults are refused with an error, not approximated.
//
// STATUS: unit tested against a fake dockercli.Exec only. It has not been run
// against a real Docker daemon, so it is "ready for a live check", not
// verified. Run `make docker-smoke` first to learn whether the host's Docker
// works at all.
package dockerbackend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Backend implements runner.Backend over the docker CLI.
type Backend struct {
	RunID       string // unique, valid per dockercli.ValidRunID
	ProjectDir  string // base for relative build contexts
	Exec        dockercli.Exec
	Poll        time.Duration // health poll gap; default 500ms
	ConfirmWait time.Duration // how long to wait for a fault to show; default 5s
	MemoryMB    int           // container memory cap; Korix default 256, NOT a scenario setting

	name, addr string
	env        *checks.Env
}

var _ runner.Backend = (*Backend)(nil)

func (b *Backend) memoryMB() int {
	if b.MemoryMB > 0 {
		return b.MemoryMB
	}
	return 256
}

func (b *Backend) poll() time.Duration {
	if b.Poll > 0 {
		return b.Poll
	}
	return 500 * time.Millisecond
}

// Setup builds (if needed), creates the labeled network and starts the
// container on a loopback-only random port.
func (b *Backend) Setup(ctx context.Context, s *scenario.Scenario) error {
	if !dockercli.ValidRunID(b.RunID) {
		return errors.New("invalid run id")
	}
	a := s.App
	// Refuse what this backend does not implement instead of ignoring it.
	if a.Data != nil {
		return errors.New("docker backend: app.data (schema/fixtures) is not supported yet")
	}
	if a.Compose != nil {
		return errors.New("docker backend: compose apps are not supported yet")
	}
	image, port := a.Image, a.Port
	if a.Build != nil {
		port = a.Build.Port
		image = "korix-app:" + b.RunID
		ctxDir := a.Build.Context
		if !filepath.IsAbs(ctxDir) {
			ctxDir = filepath.Join(b.ProjectDir, ctxDir)
		}
		args, err := dockercli.BuildArgs(b.RunID, image, ctxDir)
		if err != nil {
			return err
		}
		if a.Build.Dockerfile != "" {
			args = append(args[:len(args)-1], "-f", filepath.Join(ctxDir, a.Build.Dockerfile), ctxDir)
		}
		if _, err := b.Exec(ctx, args...); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	if image == "" || port <= 0 {
		return errors.New("docker backend: need an image and a port")
	}
	net := "korix-net-" + b.RunID
	b.name = "korix-app-" + b.RunID
	nargs, err := dockercli.NetworkCreateArgs(b.RunID, net)
	if err != nil {
		return err
	}
	if _, err := b.Exec(ctx, nargs...); err != nil {
		return fmt.Errorf("network: %w", err)
	}
	rargs, err := dockercli.RunArgs(dockercli.RunSpec{
		Name: b.name, Image: image, Labels: dockercli.Labels(b.RunID, "app"),
		Network: net, Publish: "127.0.0.1::" + strconv.Itoa(port), MemoryMB: b.memoryMB(), ReadOnly: true,
	})
	if err != nil {
		return err
	}
	if _, err := b.Exec(ctx, rargs...); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	out, err := b.Exec(ctx, "port", b.name, strconv.Itoa(port)+"/tcp")
	if err != nil {
		return fmt.Errorf("port: %w", err)
	}
	if b.addr, err = dockercli.ParsePort(out); err != nil {
		return err
	}
	name := b.name
	b.env = &checks.Env{
		BaseURL: "http://" + b.addr,
		Exec: func(ctx context.Context, cmd string) (int, string, error) {
			// `sh -c` runs inside the container, not on the host.
			o, err := b.Exec(ctx, "exec", name, "sh", "-c", cmd)
			if err == nil {
				return 0, o, nil
			}
			// Only a command's own non-zero exit is a result about the app.
			// Docker not running, a cancelled context or docker's reserved
			// exit 125 are infrastructure errors: returned as errors so the
			// runner never grades them as app failure.
			code, ok := dockercli.ExitCode(err)
			if !ok || code == 125 {
				return 0, o, fmt.Errorf("docker infrastructure error: %w", err)
			}
			if dockercli.IsDaemonError(err) {
				// Docker itself refused the exec. If the container is stopped
				// that is the app's state (a dead app fails its checks); if
				// it is running, or docker cannot be asked, it is infra.
				st, serr := b.state(ctx)
				if serr != nil || st.Running {
					return 0, o, fmt.Errorf("docker infrastructure error: %w", err)
				}
				return 1, fmt.Sprintf("container not running (status %s): %v", st.Status, err), nil
			}
			return code, o + err.Error(), nil
		},
	}
	return nil
}

// WaitHealthy polls the health path until it returns the expected status.
func (b *Backend) WaitHealthy(ctx context.Context, s *scenario.Scenario) error {
	want := s.App.Health.Status
	if want == 0 {
		want = http.StatusOK
	}
	within := s.App.Health.Within.Duration
	if within <= 0 {
		within = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	url := b.env.BaseURL + s.App.Health.Path
	var last string
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == want {
				return nil
			}
			last = "status " + strconv.Itoa(resp.StatusCode)
		} else {
			last = err.Error()
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("not healthy within %s (last: %s)", within, last)
		case <-time.After(b.poll()):
		}
	}
}

// Inject applies a fault and confirms it independently by inspecting the
// container. Only process_kill is implemented, in two explicit modes:
//
//	crash:    `docker kill --signal KILL` from the host. The kernel forces
//	          SIGKILL to a container's PID 1 when sent from outside its PID
//	          namespace (pid_namespaces(7)), so this works for any image and
//	          needs no shell or `kill` inside it.
//	graceful: `docker kill --signal TERM`. PID 1 only receives a signal it has
//	          installed a handler for, so an app that ignores TERM stays up.
//	          That is reported as Applied=false with evidence, not hidden.
func (b *Backend) Inject(ctx context.Context, f scenario.Fault) (runner.Injection, error) {
	inj := runner.Injection{FaultID: f.ID}
	if f.Type != scenario.FaultProcessKill {
		return inj, fmt.Errorf("docker backend: fault type %q is not implemented", f.Type)
	}
	var sig string
	switch f.Params["mode"] {
	case "crash":
		sig = "KILL"
	case "graceful":
		sig = "TERM"
	default:
		return inj, fmt.Errorf("docker backend: process_kill needs params.mode crash or graceful, got %q", f.Params["mode"])
	}
	if b.name == "" {
		return inj, errors.New("docker backend: inject before setup")
	}
	// The command's own result is not trusted; only the inspected state counts.
	_, _ = b.Exec(ctx, "kill", "--signal", sig, b.name)
	wait := b.confirmWait()
	deadline := time.Now().Add(wait)
	for {
		out, err := b.Exec(ctx, "inspect", b.name)
		if err != nil {
			return inj, fmt.Errorf("inspect after kill: %w", err)
		}
		st, err := dockercli.ParseInspectState(out)
		if err != nil {
			return inj, err
		}
		if !st.Running {
			inj.Applied = true
			inj.Evidence = fmt.Sprintf("mode=%s signal=%s: container %s status=%s exit=%d", f.Params["mode"], sig, b.name, st.Status, st.ExitCode)
			return inj, nil
		}
		if time.Now().After(deadline) {
			inj.Evidence = fmt.Sprintf("mode=%s signal=%s: container still running %s after the signal", f.Params["mode"], sig, wait)
			return inj, nil
		}
		select {
		case <-ctx.Done():
			return inj, ctx.Err()
		case <-time.After(b.poll()):
		}
	}
}

func (b *Backend) confirmWait() time.Duration {
	if b.ConfirmWait > 0 {
		return b.ConfirmWait
	}
	return 5 * time.Second
}

func (b *Backend) state(ctx context.Context) (dockercli.State, error) {
	out, err := b.Exec(ctx, "inspect", b.name)
	if err != nil {
		return dockercli.State{}, err
	}
	return dockercli.ParseInspectState(out)
}

// CheckEnv returns the controller-side access for checks (nil before Setup).
func (b *Backend) CheckEnv() *checks.Env { return b.env }

// Teardown removes everything carrying this run's label. Safe after a partial
// Setup. It reports leftovers rather than assuming success.
func (b *Backend) Teardown(ctx context.Context) error {
	if !dockercli.ValidRunID(b.RunID) {
		return errors.New("invalid run id; refusing to clean up")
	}
	_, cerr := dockercli.Cleanup(ctx, b.Exec, b.RunID)
	left, lerr := dockercli.Leftovers(ctx, b.Exec, b.RunID)
	var errs []error
	if cerr != nil {
		errs = append(errs, cerr)
	}
	if lerr != nil {
		errs = append(errs, lerr)
	}
	if len(left) > 0 {
		errs = append(errs, fmt.Errorf("teardown left %s", strings.Join(left, ", ")))
	}
	return errors.Join(errs...)
}
