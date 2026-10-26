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

// deadAddr is the BaseURL used when the recreated container is not running,
// so checks fail as an app result instead of reaching a stale address.
const deadAddr = "http://127.0.0.1:0"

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
	spec := dockercli.WithEnv(b.base, key, value)
	running, err := b.recreate(ctx, spec)
	if err != nil {
		return inj, err
	}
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
	_, err := b.recreate(ctx, b.base)
	return err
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
	addr := deadAddr
	if st.Running {
		out, err := b.Exec(ctx, "port", b.name, strconv.Itoa(b.port)+"/tcp")
		if err != nil {
			return false, fmt.Errorf("port after recreate: %w", err)
		}
		hostAddr, err := dockercli.ParsePort(out)
		if err != nil {
			return false, err
		}
		b.addr, addr = hostAddr, "http://"+hostAddr
	}
	next := *old
	next.BaseURL = addr
	b.setEnv(&next)
	return st.Running, nil
}
