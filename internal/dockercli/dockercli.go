// Package dockercli is the seam between Korix and the `docker` command line.
// It only builds argument lists, scopes cleanup to one run's labels, and
// parses docker's JSON output. Executing docker is behind the Exec function,
// so everything here is unit-testable without a Docker daemon.
//
// NOTHING IN THIS PACKAGE HAS BEEN RUN AGAINST A REAL DOCKER DAEMON. The
// tests use a fake Exec and synthetic output written from Docker's documented
// formats. They prove Korix builds the commands and parses the output it
// expects, not that Docker behaves that way. `make docker-smoke` is the real
// check.
package dockercli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Label keys put on every resource Korix creates.
const (
	LabelRun     = "korix.run"                 // unique id of one run
	LabelManaged = "korix.managed"             // always "true"
	LabelRole    = "korix.role"                // app, agent, helper
	runIDPattern = `^[a-z0-9][a-z0-9-]{7,62}$` // long enough to be unique
)

var runIDRe = regexp.MustCompile(runIDPattern)

// Exec runs `docker args...` and returns stdout. Implementations must not
// invoke a shell.
type Exec func(ctx context.Context, args ...string) (string, error)

// ValidRunID reports whether id is safe to use as a cleanup scope. Cleanup
// refuses anything else, so an empty or short id can never widen a filter to
// other containers.
func ValidRunID(id string) bool { return runIDRe.MatchString(id) }

// Labels returns the label set for a resource of the given role.
func Labels(runID, role string) map[string]string {
	return map[string]string{LabelRun: runID, LabelManaged: "true", LabelRole: role}
}

func labelFlags(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		out = append(out, "--label", k+"="+m[k])
	}
	return out
}

// TmpfsSizeMB is the size cap of each tmpfs mount. A Korix default, not a
// scenario setting.
const TmpfsSizeMB = 64

// RunSpec describes one container. Fields map one-to-one to docker flags.
type RunSpec struct {
	Name         string
	Image        string
	Labels       map[string]string
	Network      string
	Publish      string // e.g. "127.0.0.1::8080": random host port, loopback only
	MemoryMB     int
	CPUs         string
	PIDs         int64
	TmpfsMiB     int64
	NetworkAlias string
	Volumes      []VolumeMount
	ReadOnly     bool
	// Tmpfs are container paths mounted as empty tmpfs (the only writable
	// places when ReadOnly). Each is capped at TmpfsSizeMB and checked in RunArgs.
	Tmpfs   []string
	Env     map[string]string
	Command []string
}

type VolumeMount struct {
	Name, Target string
	ReadOnly     bool
	NoCopy       bool
}

// RunArgs builds `docker run -d ...`. It never adds --privileged, host
// networking or host mounts; a caller that wants those must not use this.
func RunArgs(s RunSpec) ([]string, error) {
	if s.Name == "" || s.Image == "" {
		return nil, errors.New("name and image are required")
	}
	if s.Labels[LabelRun] == "" || !ValidRunID(s.Labels[LabelRun]) {
		return nil, errors.New("labels must carry a valid " + LabelRun)
	}
	if strings.HasPrefix(s.Image, "-") || strings.HasPrefix(s.Name, "-") {
		return nil, errors.New("name or image looks like a flag")
	}
	a := []string{"run", "-d", "--name", s.Name}
	a = append(a, labelFlags(s.Labels)...)
	if s.Network != "" {
		a = append(a, "--network", s.Network)
	}
	if s.NetworkAlias != "" {
		if !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`).MatchString(s.NetworkAlias) {
			return nil, errors.New("invalid network alias")
		}
		a = append(a, "--network-alias", s.NetworkAlias)
	}
	if s.PIDs > 0 {
		a = append(a, "--pids-limit", fmt.Sprint(s.PIDs))
	}
	for _, m := range s.Volumes {
		if !strings.HasPrefix(m.Name, "korix-"+s.Labels[LabelRun]+"-") || !regexp.MustCompile(`^[a-z0-9_-]+$`).MatchString(m.Name) || m.Target == "/" || !strings.HasPrefix(m.Target, "/") || strings.ContainsAny(m.Target, ",:\n\r") {
			return nil, errors.New("invalid run-owned volume mount")
		}
		v := "type=volume,src=" + m.Name + ",dst=" + m.Target
		if m.NoCopy {
			v += ",volume-nocopy"
		}
		if m.ReadOnly {
			v += ",readonly"
		}
		a = append(a, "--mount", v)
	}
	if s.Publish != "" {
		a = append(a, "-p", s.Publish)
	}
	if s.MemoryMB > 0 {
		a = append(a, "--memory", fmt.Sprintf("%dm", s.MemoryMB))
	}
	if s.CPUs != "" {
		a = append(a, "--cpus", s.CPUs)
	}
	if s.ReadOnly {
		a = append(a, "--read-only")
	}
	for _, t := range s.Tmpfs {
		if t == "" || t[0] != '/' || t == "/" || strings.ContainsAny(t, ":, \t\n\r") {
			return nil, fmt.Errorf("invalid tmpfs path %q", t)
		}
		size := int64(TmpfsSizeMB)
		if s.TmpfsMiB > 0 {
			size = s.TmpfsMiB
		}
		a = append(a, "--tmpfs", fmt.Sprintf("%s:rw,nosuid,nodev,noexec,size=%dm", t, size))
	}
	envKeys := make([]string, 0, len(s.Env))
	for k := range s.Env {
		envKeys = append(envKeys, k)
	}
	sort.Strings(envKeys)
	for _, k := range envKeys {
		a = append(a, "-e", k+"="+s.Env[k])
	}
	a = append(a, s.Image)
	a = append(a, s.Command...)
	return a, nil
}

// BuildArgs builds `docker build` with run labels on the image.
func BuildArgs(runID, tag, contextDir string) ([]string, error) {
	if !ValidRunID(runID) {
		return nil, errors.New("invalid run id")
	}
	if tag == "" || contextDir == "" {
		return nil, errors.New("tag and context are required")
	}
	return []string{"build", "--label", LabelRun + "=" + runID, "--label", LabelManaged + "=true", "-t", tag, contextDir}, nil
}

// NetworkCreateArgs builds `docker network create` for one run.
func NetworkCreateArgs(runID, name string) ([]string, error) {
	if !ValidRunID(runID) || name == "" {
		return nil, errors.New("valid run id and name required")
	}
	return append(append([]string{"network", "create"}, labelFlags(Labels(runID, "network"))...), name), nil
}

// State is the part of `docker inspect` Korix reads.
type State struct {
	Running  bool
	ExitCode int
	Status   string
}

// ParseInspectState reads `docker inspect <container>` output (a JSON array).
func ParseInspectState(out string) (State, error) {
	var arr []struct {
		State struct {
			Running  bool   `json:"Running"`
			ExitCode int    `json:"ExitCode"`
			Status   string `json:"Status"`
		} `json:"State"`
	}
	if err := json.Unmarshal([]byte(out), &arr); err != nil {
		return State{}, fmt.Errorf("parse docker inspect: %w", err)
	}
	if len(arr) != 1 {
		return State{}, fmt.Errorf("expected 1 inspect result, got %d", len(arr))
	}
	s := arr[0].State
	return State{Running: s.Running, ExitCode: s.ExitCode, Status: s.Status}, nil
}

// ParseStopSignal reads Config.StopSignal from `docker inspect` output. The
// second result is false when the container sets none, in which case docker
// uses SIGTERM (docker stop reference).
func ParseStopSignal(out string) (string, bool, error) {
	var arr []struct {
		Config struct {
			StopSignal string `json:"StopSignal"`
		} `json:"Config"`
	}
	if err := json.Unmarshal([]byte(out), &arr); err != nil {
		return "", false, fmt.Errorf("parse docker inspect: %w", err)
	}
	if len(arr) != 1 {
		return "", false, fmt.Errorf("expected 1 inspect result, got %d", len(arr))
	}
	if sig := arr[0].Config.StopSignal; sig != "" {
		return sig, true, nil
	}
	return "SIGTERM", false, nil
}

// ParsePort reads `docker port <container> <port>/tcp` output such as
// "127.0.0.1:49153" and returns the host address.
func ParsePort(out string) (string, error) {
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "127.0.0.1:") {
			return line, nil
		}
	}
	return "", fmt.Errorf("no loopback port mapping in %q", strings.TrimSpace(out))
}

// Cleanup removes only the containers, networks and images that carry this
// run's labels, and returns what it removed. It refuses an invalid run id.
func Cleanup(ctx context.Context, x Exec, runID string) (removed []string, err error) {
	if !ValidRunID(runID) {
		return nil, fmt.Errorf("refusing to clean up: %q is not a valid run id", runID)
	}
	filter := "label=" + LabelRun + "=" + runID
	var errs []error
	step := func(listArgs []string, rmArgs func(id string) []string, kind string) {
		out, e := x(ctx, listArgs...)
		if e != nil {
			errs = append(errs, fmt.Errorf("list %s: %w", kind, e))
			return
		}
		for _, id := range strings.Fields(out) {
			if _, e := x(ctx, rmArgs(id)...); e != nil {
				errs = append(errs, fmt.Errorf("remove %s %s: %w", kind, id, e))
				continue
			}
			removed = append(removed, kind+" "+id)
		}
	}
	step([]string{"ps", "-aq", "--no-trunc", "--filter", filter}, func(id string) []string { return []string{"rm", "-f", id} }, "container")
	step([]string{"network", "ls", "-q", "--no-trunc", "--filter", filter}, func(id string) []string { return []string{"network", "rm", id} }, "network")
	step([]string{"volume", "ls", "-q", "--filter", filter}, func(id string) []string { return []string{"volume", "rm", id} }, "volume")
	step([]string{"image", "ls", "-q", "--no-trunc", "--filter", filter}, func(id string) []string { return []string{"image", "rm", "-f", id} }, "image")
	return removed, errors.Join(errs...)
}

// Leftovers lists resources still carrying the run's label, so teardown can
// be verified instead of assumed.
func Leftovers(ctx context.Context, x Exec, runID string) ([]string, error) {
	if !ValidRunID(runID) {
		return nil, fmt.Errorf("%q is not a valid run id", runID)
	}
	filter := "label=" + LabelRun + "=" + runID
	var left []string
	for _, q := range []struct {
		kind string
		args []string
	}{
		{"container", []string{"ps", "-aq", "--no-trunc", "--filter", filter}},
		{"network", []string{"network", "ls", "-q", "--no-trunc", "--filter", filter}},
		{"volume", []string{"volume", "ls", "-q", "--filter", filter}},
		{"image", []string{"image", "ls", "-q", "--no-trunc", "--filter", filter}},
	} {
		out, err := x(ctx, q.args...)
		if err != nil {
			return left, fmt.Errorf("list %s: %w", q.kind, err)
		}
		for _, id := range strings.Fields(out) {
			left = append(left, q.kind+" "+id)
		}
	}
	return left, nil
}

// ParseEnv reads Config.Env from `docker inspect` output into a map. Entries
// without "=" are kept with an empty value.
func ParseEnv(out string) (map[string]string, error) {
	var arr []struct {
		Config struct {
			Env []string `json:"Env"`
		} `json:"Config"`
	}
	if err := json.Unmarshal([]byte(out), &arr); err != nil {
		return nil, fmt.Errorf("parse docker inspect: %w", err)
	}
	if len(arr) != 1 {
		return nil, fmt.Errorf("expected 1 inspect result, got %d", len(arr))
	}
	m := map[string]string{}
	for _, kv := range arr[0].Config.Env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m, nil
}

// WithEnv returns a copy of the spec with key set to value. The input spec
// and its maps are not modified, so a base spec can be kept as the
// configuration to restore. It restores configuration only: a recreated
// container has fresh filesystem state and nothing here claims otherwise.
func WithEnv(s RunSpec, key, value string) RunSpec {
	out := s
	out.Env = make(map[string]string, len(s.Env)+1)
	for k, v := range s.Env {
		out.Env[k] = v
	}
	out.Env[key] = value
	return out
}

// EnvEquals reports whether the inspected container has key set to exactly
// value. The comparison is exact and internal; callers must not print value,
// since config values can be credentials.
func EnvEquals(out, key, value string) (bool, error) {
	m, err := ParseEnv(out)
	if err != nil {
		return false, err
	}
	got, ok := m[key]
	return ok && got == value, nil
}
