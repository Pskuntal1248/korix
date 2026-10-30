package dockerbackend

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// AppMetrics reveals a fixed numeric sample; no raw inspect, IDs or selectors.
func (b *Backend) AppMetrics(ctx context.Context) (string, error) {
	reader := b.ResourceReader
	if reader == nil {
		reader = b.Exec
	}
	return dockercli.ObserveMetrics(ctx, reader, b.name, b.RunID, false)
}
