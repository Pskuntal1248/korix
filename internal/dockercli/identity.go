package dockercli

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

var imageIDPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

type ImageIdentity struct {
	Role      string `json:"role"`
	Service   string `json:"service,omitempty"`
	Requested string `json:"requested"`
	LocalID   string `json:"local_id"`
}

// ContainerImage reads only the actual image ID, never config/env/headers.
func ContainerImage(ctx context.Context, e Exec, name string) (string, error) {
	out, err := e(ctx, "container", "inspect", "--format", "{{.Image}}", name)
	id := strings.TrimSpace(out)
	if err != nil || !imageIDPattern.MatchString(id) {
		return "", errors.New("actual container image identity unavailable")
	}
	return id, nil
}
func ImageID(ctx context.Context, e Exec, name string) (string, error) {
	out, err := e(ctx, "image", "inspect", "--format", "{{.Id}}", name)
	id := strings.TrimSpace(out)
	if err != nil || !imageIDPattern.MatchString(id) {
		return "", errors.New("built image identity unavailable")
	}
	return id, nil
}

// AwaitContainerImage handles the asynchronous docker-run creation boundary.
// Only the daemon's explicit absent-container response is retried. Permission,
// connection, malformed response and a real mismatched identity never retry.
// No tool/model channel is served by this observation.
func AwaitContainerImage(ctx context.Context, e Exec, name string) (string, error) {
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		if c.Err() != nil {
			return "", errors.New("agent container creation not observed before deadline")
		}
		out, err := e(c, "container", "inspect", "--format", "{{.Image}}", name)
		id := strings.TrimSpace(out)
		if err == nil {
			if !imageIDPattern.MatchString(id) {
				return "", errors.New("actual container image identity malformed")
			}
			return id, nil
		}
		var exit *ExitError
		if !errors.As(err, &exit) || exit.Code != 1 || !(strings.Contains(exit.Stderr, "No such container:") || strings.Contains(exit.Stderr, "No such object:")) {
			return "", errors.New("actual container image observation failed")
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-c.Done():
			timer.Stop()
			return "", errors.New("agent container creation not observed before deadline")
		case <-timer.C:
		}
	}
}
