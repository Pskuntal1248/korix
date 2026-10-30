package capacity

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var pinnedImage = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var safeProbeName = regexp.MustCompile(`^korix-capacity-[a-z0-9-]{1,48}$`)

// DiskProbePlan prepares a bounded, explicit capability observation. It DOES
// NOT execute. Callers must first approve this helper execution, verify an
// already-local immutable image with df support, reserve a unique name and
// arrange force-removal + absence confirmation even after timeout. It mounts
// only the daemon data root read-only, no socket or host PID namespace.
// A successful df observes free space; it never reserves or quotas disk.
func DiskProbePlan(imageID, root, name string) (run, cleanup []string, err error) {
	if !pinnedImage.MatchString(imageID) || !safeProbeName.MatchString(name) || !strings.HasPrefix(root, "/") || root == "/" || strings.ContainsAny(root, ",\n\r\x00") {
		return nil, nil, errors.New("invalid pinned image, daemon root or probe identity")
	}
	run = []string{"run", "--name", name, "--pull=never", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--memory=32m", "--memory-swap=32m", "--cpus=0.25", "--pids-limit=16", "--mount", "type=bind,src=" + root + ",dst=/probe,readonly", "--entrypoint", "df", imageID, "-Pk", "/probe"}
	cleanup = []string{"rm", "--force", name}
	return run, cleanup, nil
}
func ParseDiskProbe(raw string) (int64, error) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "Available") {
		return -1, errors.New("df output unavailable")
	}
	f := strings.Fields(lines[1])
	if len(f) != 6 || f[5] != "/probe" {
		return -1, errors.New("df filesystem identity unavailable")
	}
	n, e := strconv.ParseInt(f[3], 10, 64)
	if e != nil || n < 0 {
		return -1, fmt.Errorf("df available blocks invalid")
	}
	return n / 1024, nil
}

// ObserveDisk executes only an explicitly approved prepared capability probe.
// A timeout/error always triggers bounded cleanup and an absence check. It
// refuses an existing probe name, never pulls an image, and never prunes.
func ObserveDisk(ctx context.Context, run CommandRunner, imageID, root, name string) (freeMiB int64, err error) {
	args, cleanup, e := DiskProbePlan(imageID, root, name)
	if e != nil {
		return -1, e
	}
	inspect := []string{"ps", "-a", "--filter", "name=^/" + name + "$", "--format", "{{.Names}}"}
	before, e := run(ctx, inspect...)
	if e != nil || strings.TrimSpace(string(before)) != "" {
		return -1, errors.New("probe identity not proven unused")
	}
	id, e := run(ctx, "image", "inspect", "--format", "{{.Id}}", imageID)
	if e != nil || strings.TrimSpace(string(id)) != imageID {
		return -1, errors.New("already-local immutable probe image unavailable; no pull attempted")
	}
	defer func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, ce := run(cleanCtx, cleanup...)
		remaining, re := run(cleanCtx, inspect...)
		if ce != nil || re != nil || strings.TrimSpace(string(remaining)) != "" {
			freeMiB = -1
			err = errors.New("probe cleanup/absence not verified; capacity unavailable")
		}
	}()
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, e := run(probeCtx, args...)
	if e != nil {
		return -1, errors.New("disk capability probe failed; no capacity inferred")
	}
	return ParseDiskProbe(string(raw))
}
