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
	"sync"
	"time"

	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
)

// Backend implements runner.Backend over the docker CLI.
type Backend struct {
	diagnosisEnabled        bool
	diagnosisSubmission     *diagnosis.Submission
	sourcePlan              *sourcerepair.Plan
	sourceDir               string
	sourceSink              func(sourcerepair.Event) error
	sourceSequence          int
	sourceCurrentImage      string
	sourceSnapshot          bool
	sourceDeployments       int
	sourceDeploymentPending bool
	sourceFaultSHA256       string
	sourceErr               error
	readiness               *scenario.Scenario
	TCPProbe                func(context.Context) error // fixed controller probe, not caller selection
	InitialEnv              map[string]string           // explicit admitted non-secret startup config

	// ExpectedAppImage/ExpectedAgentImage are controller-owned immutable reset
	// IDs. When present a tag/build resolving to another image refuses before
	// starting app/network resources. Empty keeps single-run capture behavior.
	PreparedAgentImage string // reuse one prepared immutable agent build in finite experiments
	InternalNetwork    bool   // finite stateless experiment disallows external dependencies
	ExpectedAppImage   string
	ExpectedAgentImage string
	RunID              string // unique, valid per dockercli.ValidRunID
	InitialCommand     []string
	ProjectDir         string // base for relative build contexts
	Exec               dockercli.Exec
	Poll               time.Duration                         // health poll gap; default 500ms
	ConfirmWait        time.Duration                         // how long to wait for a fault to show; default 5s
	PortResolver       func(context.Context) (string, error) // controller-owned relay for internal graph services
	NetworkOverride    string                                // controller-created network only; not imported verbatim
	ServiceID          string
	CPUQuota           string
	PIDs               int64
	TmpfsMiB           int64
	Volumes            []dockercli.VolumeMount
	MemoryMB           int // container memory cap; Korix default 256, NOT a scenario setting
	// WritableRoot gives the app a writable root filesystem. Off by default:
	// the app root is read-only and only the scenario's app.writable_paths are
	// writable (empty tmpfs). Turn this on only deliberately, since it loosens
	// the isolation for every app.
	WritableRoot bool
	// LogsExec runs `docker logs`; it should merge stderr (OSExecCombined).
	// When nil, Exec is used.
	ResourceReader   dockercli.Exec // bounded fixed read-only resource projection
	LogsExec         dockercli.Exec
	ServiceLogReader func(context.Context, string) (string, bool, error)

	Images            []dockercli.ImageIdentity
	invariantBaseline string
	agentImage        string // set by Setup when the scenario's agent has a build

	name, addr string
	port       int
	base       dockercli.RunSpec // the app container as Setup created it (never changes)
	cur        dockercli.RunSpec // the live app container as Korix last created it: base plus applied env changes
	mu         sync.Mutex        // guards env, which a recreate replaces
	env        *checks.Env
}

var _ runner.Backend = (*Backend)(nil)

// NewOS is the backend the CLI runs and the live tests use, so both share the
// same options: real docker, stderr merged into the startup-failure log tail,
// read-only root with only the scenario's writable paths.
func NewOS(runID, projectDir string) *Backend {
	return &Backend{RunID: runID, ProjectDir: projectDir, Exec: dockercli.OSExec, ResourceReader: dockercli.OSResourceRead, LogsExec: dockercli.OSExecCombined}
}

// AgentImage is the agent image Setup built ("" when the scenario has none).
func (b *Backend) AgentImage() string { return b.agentImage }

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
	b.mu.Lock()
	b.diagnosisEnabled = s.Diagnosis != nil
	b.diagnosisSubmission = nil
	b.mu.Unlock()
	local := *s
	if e := b.prepareSource(ctx, &local); e != nil {
		return e
	}
	local.App.Health = s.App.Health
	b.readiness = &local
	if !dockercli.ValidRunID(b.RunID) {
		return errors.New("invalid run id")
	}
	a := local.App
	if e := application.ValidateCommand(b.InitialCommand); e != nil {
		return e
	}
	if e := application.ValidateEnvironment(b.InitialEnv); e != nil {
		return e
	}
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
		if b.ServiceID != "" {
			image += "-" + b.ServiceID
		}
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
	if b.PreparedAgentImage != "" {
		id, e := dockercli.ImageID(ctx, b.Exec, b.PreparedAgentImage)
		if e != nil || id != b.PreparedAgentImage {
			return errors.New("prepared immutable agent unavailable")
		}
		b.agentImage = id
		b.Images = append(b.Images, dockercli.ImageIdentity{Role: "agent", Requested: id, LocalID: id})
	} else if ab := s.Agent; ab != nil && ab.Build != nil {
		ctxDir := ab.Build.Context
		if !filepath.IsAbs(ctxDir) {
			ctxDir = filepath.Join(b.ProjectDir, ctxDir)
		}
		img := "korix-agent:" + b.RunID
		args, err := dockercli.BuildArgs(b.RunID, img, ctxDir)
		if err != nil {
			return err
		}
		if ab.Build.Dockerfile != "" {
			args = append(args[:len(args)-1], "-f", filepath.Join(ctxDir, ab.Build.Dockerfile), ctxDir)
		}
		if _, err := b.Exec(ctx, args...); err != nil {
			return fmt.Errorf("agent build: %w", err)
		}
		id, e := dockercli.ImageID(ctx, b.Exec, img)
		if e != nil {
			return e
		}
		if b.ExpectedAgentImage != "" && b.ExpectedAgentImage != id {
			return errors.New("agent image differs from immutable reset contract")
		}
		b.agentImage = id
		b.Images = append(b.Images, dockercli.ImageIdentity{Role: "agent", Requested: img, LocalID: id})
	}
	if image == "" || port <= 0 {
		return errors.New("docker backend: need an image and a port")
	}
	// Resolve before launch. Starting a tag and merely inspecting afterwards
	// allows mutable-tag races to run an unapproved baseline image briefly.
	requestedImage := image
	resolvedImage, err := dockercli.PrepareImage(ctx, b.Exec, image, a.Build == nil && b.ExpectedAppImage == "")
	if err != nil {
		return err
	}
	if b.ExpectedAppImage != "" && resolvedImage != b.ExpectedAppImage {
		return errors.New("app image differs from immutable reset contract")
	}
	if b.ExpectedAgentImage != "" && b.agentImage == "" {
		return errors.New("expected agent image was not built")
	}
	image = resolvedImage
	net := "korix-net-" + b.RunID
	b.name = "korix-app-" + b.RunID
	if b.ServiceID != "" {
		b.name += "-" + b.ServiceID
	}
	if b.NetworkOverride != "" {
		net = b.NetworkOverride
	}
	nargs, err := dockercli.NetworkCreateArgs(b.RunID, net)
	if err != nil {
		return err
	}
	if b.NetworkOverride == "" {
		if b.InternalNetwork {
			nargs = append(nargs[:len(nargs)-1], "--internal", net)
		}
		if _, err := b.Exec(ctx, nargs...); err != nil {
			return fmt.Errorf("network: %w", err)
		}
	}
	b.port = port
	b.base = dockercli.RunSpec{
		Command: append([]string(nil), b.InitialCommand...), Name: b.name, Image: image, Labels: dockercli.Labels(b.RunID, "app"),
		Network: net, Publish: "127.0.0.1::" + strconv.Itoa(port), MemoryMB: b.memoryMB(), ReadOnly: !b.WritableRoot,
		Tmpfs:        append([]string(nil), a.WritablePaths...),
		NetworkAlias: b.ServiceID, CPUs: b.CPUQuota, PIDs: b.PIDs, TmpfsMiB: b.TmpfsMiB, Volumes: b.Volumes,
	}
	if b.PortResolver != nil {
		b.base.Publish = ""
	}
	b.base.Env = map[string]string{}
	for k, v := range b.InitialEnv {
		b.base.Env[k] = v
	}
	b.cur = b.base
	if err := b.startApp(ctx, b.base); err != nil {
		return err
	}
	id, e := dockercli.ContainerImage(ctx, b.Exec, b.name)
	if e != nil {
		return e
	}
	if id != resolvedImage {
		return errors.New("launched app image differs from resolved baseline")
	}
	b.Images = append(b.Images, dockercli.ImageIdentity{Role: "app", Service: b.ServiceID, Requested: requestedImage, LocalID: id})
	b.base.Image = id
	b.cur.Image = id
	snapshot, e := dockercli.InvariantSnapshot(ctx, b.Exec, b.name)
	if e != nil {
		return e
	}
	b.invariantBaseline = snapshot
	name := b.name
	b.setEnv(&checks.Env{
		BaseURL: "http://" + b.addr,
		Stopped: b.stoppedHook,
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
	})
	return nil
}

// startApp runs the spec and records the published address.
func (b *Backend) startApp(ctx context.Context, spec dockercli.RunSpec) error {
	rargs, err := dockercli.RunArgs(spec)
	if err != nil {
		return err
	}
	if _, err := b.Exec(ctx, rargs...); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if b.PortResolver != nil {
		addr, e := b.PortResolver(ctx)
		if e != nil {
			return e
		}
		b.addr = addr
		return nil
	}
	out, err := b.Exec(ctx, "port", b.name, strconv.Itoa(b.port)+"/tcp")
	if err != nil {
		return b.startupFailure(ctx, err)
	}
	b.addr, err = dockercli.ParsePort(out)
	return err
}

// healthDiagnostics captures the app container state and last log lines so a
// failed health window stays diagnosable after teardown removes the
// container. A bare "connection refused" cannot distinguish an app that never
// listened from one that died after the port check; the logs can. It must not
// reuse the expired health-window context: with the deadline already done the
// inspect and log calls fail instantly and the failure would report nothing.
func (b *Backend) healthDiagnostics() string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state := "container state unavailable"
	if b.Exec != nil {
		if st, err := b.state(ctx); err == nil {
			state = fmt.Sprintf("container status %q exit %d running %v", st.Status, st.ExitCode, st.Running)
		} else {
			state = "container state unavailable (" + truncateDiag(redactLog(err.Error())) + ")"
		}
	}
	le := b.LogsExec
	if le == nil {
		le = b.Exec
	}
	logs := ""
	if le != nil {
		out, err := le(ctx, "logs", "--tail", "20", b.name)
		logs = redactLog(strings.TrimSpace(out))
		if len(logs) > 800 {
			logs = logs[len(logs)-800:]
		}
		if logs == "" && err != nil {
			logs = "no log output (" + truncateDiag(redactLog(err.Error())) + ")"
		}
	}
	if logs == "" {
		logs = "no log output"
	}
	return "; " + state + "; last log lines (best-effort redacted, may still hold secrets; local output only): " + logs
}

func truncateDiag(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	return s
}

// startupFailure explains a failed port lookup. A container that exited right
// after start has no published port, so the bare docker error ("No public
// port") hides the real cause. When the app is stopped, report its exit code
// and the tail of its logs; otherwise keep the original error.
func (b *Backend) startupFailure(ctx context.Context, portErr error) error {
	st, serr := b.state(ctx)
	if serr != nil || st.Running {
		return fmt.Errorf("port: %w", portErr)
	}
	logs := ""
	le := b.LogsExec
	if le == nil {
		le = b.Exec
	}
	if out, err := le(ctx, "logs", "--tail", "20", b.name); err == nil || out != "" {
		logs = redactLog(strings.TrimSpace(out))
		if len(logs) > 800 {
			logs = logs[len(logs)-800:]
		}
	}
	msg := fmt.Sprintf("app container exited right after start (status %s, exit code %d); the app never ran", st.Status, st.ExitCode)
	if logs != "" {
		msg += "; last log lines (best-effort redacted, may still hold secrets; local output only): " + logs
	} else {
		msg += "; no log output"
	}
	return errors.New(msg)
}

func (b *Backend) setEnv(e *checks.Env) {
	b.mu.Lock()
	b.env = e
	b.mu.Unlock()
}

// WaitHealthy polls the health path until it returns the expected status.
func (b *Backend) WaitHealthy(ctx context.Context, s *scenario.Scenario) error {
	if s.App.Health.TCP {
		return b.waitTCP(ctx, s)
	}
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
	var last string
	for {
		url := b.CheckEnv().BaseURL + s.App.Health.Path
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := (&http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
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
			return fmt.Errorf("not healthy within %s (last: %s)%s", within, last, b.healthDiagnostics())
		case <-time.After(b.poll()):
		}
	}
}

// Inject applies a fault and confirms it by inspecting the container, never
// by trusting the command's exit. Implemented: process_kill (below) and
// config_failure with source env (envfault.go).
//
//	crash (default): `docker kill --signal KILL` from the host. SIGKILL is
//	  forced by the kernel when sent from outside the container's PID
//	  namespace (pid_namespaces(7)), so it works for any image and needs
//	  nothing inside it.
//	graceful: `docker stop --time <grace>`. Docker sends the container's
//	  configured stop signal (image STOPSIGNAL or --stop-signal; SIGTERM when
//	  none), waits grace, then SIGKILLs it (docker stop reference). Korix does
//	  not override the image's intent; it records the effective signal. The
//	  evidence is measured facts only. Whether the app exited by itself or was
//	  force-killed is NOT determined: exit 137 can also come from other kills,
//	  and timing is only suggestive.
func (b *Backend) Inject(ctx context.Context, f scenario.Fault) (runner.Injection, error) {
	inj := runner.Injection{FaultID: f.ID}
	if f.Type == scenario.FaultSourceOverlay {
		return b.injectSource(ctx, f)
	}
	if f.Type == scenario.FaultConfigFailure {
		return b.injectEnv(ctx, inj, f)
	}
	if f.Type != scenario.FaultProcessKill {
		return inj, fmt.Errorf("docker backend: fault type %q is not implemented", f.Type)
	}
	if b.name == "" {
		return inj, errors.New("docker backend: inject before setup")
	}
	mode, defaulted := f.Params["mode"], false
	if mode == "" {
		mode, defaulted = "crash", true
	}
	label := "mode=" + mode
	if defaulted {
		label += " (default)"
	}
	switch mode {
	case "crash":
		return b.injectCrash(ctx, inj, label)
	case "graceful":
		return b.injectGraceful(ctx, inj, label, f.Params["grace"])
	}
	return inj, fmt.Errorf("docker backend: process_kill mode %q is not supported", mode)
}

func (b *Backend) injectCrash(ctx context.Context, inj runner.Injection, label string) (runner.Injection, error) {
	_, _ = b.Exec(ctx, "kill", "--signal", "KILL", b.name)
	wait := b.confirmWait()
	deadline := time.Now().Add(wait)
	for {
		st, err := b.state(ctx)
		if err != nil {
			return inj, fmt.Errorf("inspect after kill: %w", err)
		}
		if !st.Running {
			inj.Applied = true
			inj.Evidence = fmt.Sprintf("%s signal=SIGKILL: container %s status=%s exit=%d", label, b.name, st.Status, st.ExitCode)
			return inj, nil
		}
		if time.Now().After(deadline) {
			inj.Evidence = fmt.Sprintf("%s signal=SIGKILL: container still running %s after the signal", label, wait)
			return inj, nil
		}
		select {
		case <-ctx.Done():
			return inj, ctx.Err()
		case <-time.After(b.poll()):
		}
	}
}

func (b *Backend) injectGraceful(ctx context.Context, inj runner.Injection, label, graceParam string) (runner.Injection, error) {
	grace := scenario.DefaultGrace
	if graceParam != "" {
		d, err := time.ParseDuration(graceParam)
		if err != nil || d < scenario.MinGrace || d > scenario.MaxGrace {
			return inj, fmt.Errorf("docker backend: invalid grace %q", graceParam)
		}
		grace = d
	}
	out, err := b.Exec(ctx, "inspect", b.name)
	if err != nil {
		return inj, fmt.Errorf("inspect before stop: %w", err)
	}
	sig, configured, err := dockercli.ParseStopSignal(out)
	if err != nil {
		return inj, err
	}
	src := "docker default"
	if configured {
		src = "configured by the image or container"
	}
	secs := int(grace / time.Second)
	// docker stop blocks for up to grace, so give the call that long plus slack.
	sctx, cancel := context.WithTimeout(ctx, grace+30*time.Second)
	defer cancel()
	start := time.Now()
	_, _ = b.Exec(sctx, "stop", "--time", strconv.Itoa(secs), b.name)
	elapsed := time.Since(start).Round(10 * time.Millisecond)
	st, err := b.state(ctx)
	if err != nil {
		return inj, fmt.Errorf("inspect after stop: %w", err)
	}
	facts := fmt.Sprintf("%s stop_signal=%s (%s) grace=%ds elapsed=%s", label, sig, src, secs, elapsed)
	if st.Running {
		inj.Evidence = facts + ": container still running after docker stop"
		return inj, nil
	}
	inj.Applied = true
	inj.Evidence = fmt.Sprintf("%s: container %s status=%s exit=%d; whether it exited on its own or was force-killed after the grace period is not determined", facts, b.name, st.Status, st.ExitCode)
	return inj, nil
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
func (b *Backend) CheckEnv() *checks.Env {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.env
}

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

func (b *Backend) RuntimeImages() []dockercli.ImageIdentity {
	return append([]dockercli.ImageIdentity(nil), b.Images...)
}

// SubmitDiagnosis freezes one candidate without consulting private expected truth.
func (b *Backend) SubmitDiagnosis(ctx context.Context, component, cause string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := diagnosis.Valid(component, cause); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.diagnosisEnabled || component != "app" {
		return errors.New("diagnosis outside declared single app")
	}
	if b.diagnosisSubmission != nil {
		return errors.New("diagnosis already submitted")
	}
	b.diagnosisSubmission = &diagnosis.Submission{Component: component, Cause: cause}
	return nil
}
func (b *Backend) DiagnosisSubmission() *diagnosis.Submission {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.diagnosisSubmission == nil {
		return nil
	}
	copy := *b.diagnosisSubmission
	return &copy
}
