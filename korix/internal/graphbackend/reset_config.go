package graphbackend

import (
	"context"
	"errors"
)

// ReadResetConfiguration covers actual service startup config, not observer
// topology, named-volume contents or workload state. Keep this map private.
func (b *Backend) ReadResetConfiguration(ctx context.Context) (map[string]string, error) {
	if b.primary == nil || len(b.order) == 0 || len(b.services) != len(b.order) {
		return nil, errors.New("reset configuration unavailable before complete setup")
	}
	out := map[string]string{}
	for _, id := range b.order {
		service := b.services[id]
		if service == nil {
			return nil, errors.New("reset service configuration missing")
		}
		config, err := service.ReadResetConfiguration(ctx)
		if err != nil {
			return nil, err
		}
		key := "service-" + id
		if _, exists := out[key]; exists || len(config) != 1 || config["app"] == "" {
			return nil, errors.New("reset service configuration inventory invalid")
		}
		out[key] = config["app"]
	}
	return out, nil
}
