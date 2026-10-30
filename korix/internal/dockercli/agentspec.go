package dockercli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// AgentSpec describes the container an external agent runs in. It is a
// separate type from RunSpec on purpose: the agent container has a fixed,
// restrictive shape that a caller cannot loosen, so there is no field for
// privileged mode, host networking, mounts, devices, capabilities or the
// Docker socket. Whatever is not here cannot be asked for.
//
// This is argument construction only. Whether the flags give the isolation
// they are meant to give is only established by running them on a real daemon;
// until then they are an intent, not a verified property.
type AgentSpec struct {
	Name  string
	Image string
	RunID string
	// Network is "" for no network at all (--network none, the default). A
	// non-empty value must be a user-defined network name; host, bridge,
	// default and container:<x> are refused. A shared network is not an
	// isolation boundary by itself (see docs/agent-runtime.md).
	Network  string
	MemoryMB int    // 0 means DefaultAgentMemoryMB
	Pids     int    // 0 means DefaultAgentPids
	CPUs     string // optional, e.g. "1"
	User     string // 0 means DefaultAgentUser
	// Env are non-secret values passed as NAME=value (visible in argv and
	// docker inspect). Task text and the gateway URL go here, never a token.
	Env map[string]string
	// SecretEnv are NAMES only. Docker reads each value from the docker CLI
	// process's own environment, so the value never appears in argv. The value
	// is still in the container's config (docker inspect) for anyone with
	// access to the Docker daemon; that is the same party Korix already trusts.
	SecretEnv []string
	Command   []string
	// Stream runs the container attached with stdin open (`docker run -i`)
	// instead of detached. The agent talks to the controller over its own
	// stdin/stdout, so it needs no network, no port and no token: the pipe is
	// the channel. Its stderr is for local diagnostics only.
	Stream bool
}

// Korix defaults for the agent container; not scenario settings.
const (
	DefaultAgentMemoryMB = 512
	DefaultAgentPids     = 128
	DefaultAgentUser     = "65534:65534" // nobody
	AgentWorkdir         = "/work"
	AgentTmpfsMB         = 64
)

var envNameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

var forbiddenNetworks = map[string]bool{"host": true, "bridge": true, "default": true, "none": true}

// AgentRunArgs builds `docker run -d` for an agent container: read-only root,
// one small noexec tmpfs workdir, all capabilities dropped, no-new-privileges,
// pid/memory limits, non-root, no network unless one is named, no mounts.
func AgentRunArgs(s AgentSpec) ([]string, error) {
	if s.Name == "" || s.Image == "" {
		return nil, errors.New("name and image are required")
	}
	if !ValidRunID(s.RunID) {
		return nil, errors.New("invalid run id")
	}
	for _, v := range []string{s.Name, s.Image, s.User, s.Network} {
		if strings.HasPrefix(v, "-") {
			return nil, errors.New("name, image, user or network looks like a flag")
		}
	}
	net := "none"
	if s.Network != "" {
		if forbiddenNetworks[strings.ToLower(s.Network)] || strings.Contains(s.Network, ":") || strings.ContainsAny(s.Network, " \t\n,=") {
			return nil, fmt.Errorf("network %q is not allowed for an agent", s.Network)
		}
		net = s.Network
	}
	if s.User != "" && !regexp.MustCompile(`^[0-9]{1,10}(:[0-9]{1,10})?$`).MatchString(s.User) {
		return nil, errors.New("user must be a numeric uid[:gid] (never root's name or 0)")
	}
	user := s.User
	if user == "" {
		user = DefaultAgentUser
	}
	if user == "0" || strings.HasPrefix(user, "0:") {
		return nil, errors.New("agent must not run as uid 0")
	}
	mem, pids := s.MemoryMB, s.Pids
	if mem <= 0 {
		mem = DefaultAgentMemoryMB
	}
	if pids <= 0 {
		pids = DefaultAgentPids
	}
	mode := "-d"
	if s.Stream {
		mode = "-i"
	}
	a := []string{"run", mode, "--name", s.Name}
	a = append(a, labelFlags(Labels(s.RunID, "agent"))...)
	a = append(a,
		"--network", net,
		"--read-only",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--user", user,
		"--pids-limit", fmt.Sprint(pids),
		"--memory", fmt.Sprintf("%dm", mem),
		"--memory-swap", fmt.Sprintf("%dm", mem),
		"--tmpfs", fmt.Sprintf("%s:rw,nosuid,nodev,noexec,size=%dm,mode=1777", AgentWorkdir, AgentTmpfsMB),
		"--workdir", AgentWorkdir,
	)
	if s.CPUs != "" {
		if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`).MatchString(s.CPUs) {
			return nil, errors.New("invalid cpus")
		}
		a = append(a, "--cpus", s.CPUs)
	}
	keys := make([]string, 0, len(s.Env))
	for k := range s.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !envNameRe.MatchString(k) {
			return nil, fmt.Errorf("invalid env name %q", k)
		}
		// Reply-cap metadata contains TOKEN in its name, but is not a secret.
		// Exempt only this exact field with the admitted bounded integer shape.
		if k == "KORIX_MODEL_MAX_TOKENS" {
			cap, err := strconv.Atoi(s.Env[k])
			if err != nil || cap < 1 || cap > 65536 || fmt.Sprint(cap) != s.Env[k] {
				return nil, errors.New("invalid controller reply cap metadata")
			}
		} else if looksSecretName(k) {
			return nil, fmt.Errorf("env %q looks like a credential: pass it through SecretEnv so it stays out of argv", k)
		}
		a = append(a, "-e", k+"="+s.Env[k])
	}
	for _, k := range s.SecretEnv {
		if !envNameRe.MatchString(k) {
			return nil, fmt.Errorf("invalid secret env name %q", k)
		}
		if _, dup := s.Env[k]; dup {
			return nil, fmt.Errorf("env %q is in both Env and SecretEnv", k)
		}
		a = append(a, "-e", k) // value comes from the docker CLI's environment
	}
	a = append(a, s.Image)
	a = append(a, s.Command...)
	return a, nil
}

func looksSecretName(k string) bool {
	k = strings.ToUpper(k)
	for _, w := range []string{"KEY", "SECRET", "TOKEN", "PASSWORD", "PASSWD"} {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

// OSExecWithEnv is OSExec with extra NAME=value entries added to the docker
// CLI process's environment, so `-e NAME` can pass a secret without putting it
// in argv (visible to `ps`). It is the only way Korix hands the agent its token.
func OSExecWithEnv(extra []string) Exec {
	return func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Env = append(os.Environ(), extra...)
		return runCaptured(ctx, cmd, args)
	}
}
