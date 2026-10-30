package dockerbackend

import (
	"context"
	"errors"

	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ReadResetImages reads current Docker identities, not the cached report list.
// The caller must compare these controller-private identities with its immutable
// contract before fault injection or agent execution. This covers images only:
// writable volume contents, source and agent launch still need separate checks.
func (b *Backend) ReadResetImages(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.Exec == nil || b.name == "" || b.base.Image == "" {
		return nil, errors.New("reset images unavailable before setup")
	}
	app, err := dockercli.ContainerImage(ctx, b.Exec, b.name)
	if err != nil {
		return nil, err
	}
	if app != b.base.Image {
		return nil, errors.New("app image changed since baseline setup")
	}
	images := map[string]string{"app": app}
	if b.agentImage != "" {
		agent, err := dockercli.ImageID(ctx, b.Exec, b.agentImage)
		if err != nil {
			return nil, err
		}
		if agent != b.agentImage {
			return nil, errors.New("agent image changed since baseline setup")
		}
		images["agent"] = agent
	}
	return images, nil
}
