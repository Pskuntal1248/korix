package dockerbackend

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// injectEnv implements config_failure with source env. A container's
// environment is fixed at creation, so the app container is removed and
// recreated from the base spec with one variable overridden.
//
// Applied means docker inspect shows the variable with exactly the requested
// value. It does not mean the app is running: a bad setting can stop the app
// from starting, and that is a manifestation for the checks to find. The
// value is never written to evidence.
func (b *Backend) injectEnv(ctx context.Context, inj runner.Injection, f scenario.Fault) (runner.Injection, error) {
	if f.ConfigSource() != "env" {
		return inj, fmt.Errorf("docker backend: config_failure source %q is not implemented", f.ConfigSource())
	}
	if b.name == "" {
		return inj, errors.New("docker backend: inject before setup")
	}
	key, value := f.Params["key"], f.Params["value"]
	spec := dockercli.WithEnv(b.cur, key, value)
	running, err := b.recreate(ctx, spec)
	if err != nil {
		return inj, err
	}
	b.cur = spec
	out, err := b.Exec(ctx, "inspect", b.name)
	if err != nil {
		return inj, fmt.Errorf("inspect after recreate: %w", err)
	}
	ok, err := dockercli.EnvEquals(out, key, value)
	if err != nil {
		return inj, err
	}
	state := "running"
	if !running {
		state = "not running"
	}
	if !ok {
		inj.Evidence = fmt.Sprintf("environment variable %s not found with the requested value (value not shown); container %s", key, state)
		return inj, nil
	}
	inj.Applied = true
	inj.Evidence = fmt.Sprintf("environment variable %s matches the requested value (value not shown); app container recreated from the base spec, new container %s; filesystem state is not preserved", key, state)
	return inj, nil
}

// Reset recreates the app container from the base spec. It restores
// configuration only: the new container has fresh filesystem state, nothing
// is carried over, and no isolation or comparable-trial claim follows.
func (b *Backend) Reset(ctx context.Context) error {
	if b.name == "" {
		return errors.New("docker backend: reset before setup")
	}
	if _, err := b.recreate(ctx, b.base); err != nil {
		return err
	}
	b.cur = b.base
	return nil
}

// Env returns the environment variables Korix itself set on the live app
// container: the base spec plus any applied config change. It is Korix's own
// record, not `docker inspect`, so it never includes values baked into the
// image or inherited from the host, and it is what an agent-facing view may be
// built from. It cannot show a variable the image defines. The caller decides
// what to reveal; these are real values, possibly credentials.
func (b *Backend) Env(ctx context.Context) (map[string]string, error) {
	if b.name == "" {
		return nil, errors.New("docker backend: env before setup")
	}
	out := make(map[string]string, len(b.cur.Env))
	for k, v := range b.cur.Env {
		out[k] = v
	}
	return out, nil
}

// SetEnv changes one variable on the CURRENT app configuration. Because a
// container's environment is fixed at creation, the app container is removed
// and recreated from the current spec (base plus every change so far, so an
// injected fault is kept unless this very call overrides that variable).
// Everything in the container's writable layer or tmpfs is lost; the returned
// note says so. The value is never returned. There is deliberately no
// agent-facing reset: restoring the base is the controller's Reset.
func (b *Backend) SetEnv(ctx context.Context, key, value string) (string, error) {
	if b.name == "" {
		return "", errors.New("docker backend: set_env before setup")
	}
	if key == "" {
		return "", errors.New("docker backend: empty variable name")
	}
	spec := dockercli.WithEnv(b.cur, key, value)
	running, err := b.recreate(ctx, spec)
	if err != nil {
		return "", err
	}
	b.cur = spec
	out, err := b.Exec(ctx, "inspect", b.name)
	if err != nil {
		return "", fmt.Errorf("inspect after recreate: %w", err)
	}
	ok, err := dockercli.EnvEquals(out, key, value)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("variable %s was not found with the requested value after recreating the app", key)
	}
	state := "running"
	if !running {
		state = "not running"
	}
	return fmt.Sprintf("The app container was recreated and is %s. Files changed inside the app container since it started are gone.", state), nil
}

// recreate removes the app container, starts it from spec and swaps the
// CheckEnv address. It reports whether the new container is running.
func (b *Backend) recreate(ctx context.Context, spec dockercli.RunSpec) (bool, error) {
	if _, err := b.Exec(ctx, "rm", "-f", b.name); err != nil {
		return false, fmt.Errorf("remove app container: %w", err)
	}
	rargs, err := dockercli.RunArgs(spec)
	if err != nil {
		return false, err
	}
	if _, err := b.Exec(ctx, rargs...); err != nil {
		return false, fmt.Errorf("recreate: %w", err)
	}
	old := b.CheckEnv()
	st, serr := b.state(ctx)
	if serr != nil {
		return false, fmt.Errorf("inspect after recreate: %w", serr)
	}
	addr := ""
	if st.Running {
		hostAddr, perr := b.publishedAddr(ctx)
		switch {
		case perr == nil:
			b.addr, addr = hostAddr, "http://"+hostAddr
		default:
			// The app may have exited between the inspect and the port
			// lookup, which an expected config fault can cause. Ask again:
			// stopped is an app state; still running, or unknown, is infra.
			st2, serr2 := b.state(ctx)
			if serr2 != nil || st2.Running {
				return false, fmt.Errorf("port after recreate: %w", perr)
			}
			st = st2
		}
	}
	next := *old
	next.BaseURL = addr // empty when stopped; Stopped answers before any request
	next.Stopped = b.stoppedHook
	b.setEnv(&next)
	return addr != "", nil
}

func (b *Backend) publishedAddr(ctx context.Context) (string, error) {
	if b.PortResolver != nil {
		return b.PortResolver(ctx)
	}
	out, err := b.Exec(ctx, "port", b.name, strconv.Itoa(b.port)+"/tcp")
	if err != nil {
		return "", err
	}
	return dockercli.ParsePort(out)
}

// stoppedHook is the checks.Env.Stopped for this backend: it asks docker
// whether the app container is running. Residual race: the state can change
// right after the answer, so a check may see "running" and then find the app
// gone, which then fails as unreachable (still an app result).
func (b *Backend) stoppedHook(ctx context.Context) (string, bool, error) {
	st, err := b.state(ctx)
	if err != nil {
		return "", false, err
	}
	if st.Running {
		return "", false, nil
	}
	return fmt.Sprintf("app container not running (status %s, exit code %d)", st.Status, st.ExitCode), true, nil
}
