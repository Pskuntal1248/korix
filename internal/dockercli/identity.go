package dockercli

import (
	"context"
	"errors"
	"regexp"
	"strings"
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
