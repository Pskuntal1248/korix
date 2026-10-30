package dockercli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// PrepareImage separates setup-time acquisition from immutable container launch.
// A failed inspect alone never proves absence: a healthy daemon list must confirm
// no matching local image before one pull is attempted. Built/reset-ID images
// cannot trigger a registry pull. Context bounds apply to every preparation call.
func PrepareImage(ctx context.Context, e Exec, reference string, allowPull bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if e == nil || reference == "" || len(reference) > 512 || strings.HasPrefix(reference, "-") || strings.ContainsAny(reference, " \t\r\n\x00") {
		return "", errors.New("invalid image preparation reference")
	}
	id, err := ImageID(ctx, e, reference)
	if err == nil {
		return id, nil
	}
	if !allowPull || imageIDPattern.MatchString(reference) {
		return "", errors.New("required local immutable/built image unavailable")
	}
	listed, err := e(ctx, "image", "ls", "--quiet", "--no-trunc", reference)
	if err != nil {
		return "", errors.New("image preparation could not confirm local availability; Docker unavailable")
	}
	if strings.TrimSpace(listed) != "" {
		return "", errors.New("existing image identity could not be verified; refusing pull")
	}
	if _, err = e(ctx, "pull", reference); err != nil {
		return "", fmt.Errorf("image preparation could not pull %s; check registry access, network and disk capacity", reference)
	}
	id, err = ImageID(ctx, e, reference)
	if err != nil {
		return "", errors.New("pulled image identity unavailable; refusing mutable launch")
	}
	return id, nil
}
