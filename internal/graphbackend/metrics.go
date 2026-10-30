package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

const metricsInspect = dockercli.MetricsInspectFormat
const metricsFormat = dockercli.MetricsSampleFormat

// ServiceMetrics is a single owned-service Docker sample, not metrics history.
func (b *Backend) ServiceMetrics(c context.Context, id string) (string, error) {
	if b.services[id] == nil {
		return "", errors.New("service outside graph")
	}
	reader := b.ResourceReader
	if reader == nil {
		reader = b.Exec
	}
	return dockercli.ObserveMetrics(c, reader, "korix-app-"+b.RunID+"-"+id, b.RunID, true)
}
