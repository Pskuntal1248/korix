package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ReadResetConfiguration returns a private actual app-config digest. Image
// availability, topology, writable state and the later agent launch remain
// separate checks. It does not capture or authorize a new baseline.
func (b *Backend) ReadResetConfiguration(ctx context.Context) (map[string]string, error) {
	if b.name == "" || b.base.Image == "" {
		return nil, errors.New("reset configuration unavailable before setup")
	}
	digest, err := dockercli.ResetConfigDigest(ctx, b.Exec, b.name, b.RunID)
	if err != nil {
		return nil, err
	}
	return map[string]string{"app": digest}, nil
}
