package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ReadResetTopology covers actual service resources and selected topology,
// not observers, full firewall/IPAM state, named-volume contents or workload state.
// App/control network selected policy is independently read and included.
// Keep this map private.
func (b *Backend) ReadResetTopology(ctx context.Context) (map[string]string, error) {
	if b.primary == nil || len(b.order) == 0 || len(b.services) != len(b.order) {
		return nil, errors.New("reset topology unavailable before complete setup")
	}
	out := map[string]string{}
	for _, id := range b.order {
		service := b.services[id]
		if service == nil {
			return nil, errors.New("reset service topology missing")
		}
		config, err := service.ReadResetTopology(ctx)
		if err != nil {
			return nil, err
		}
		key := "service-" + id
		if _, exists := out[key]; exists || len(config) != 1 || config["app"] == "" {
			return nil, errors.New("reset service topology inventory invalid")
		}
		out[key] = config["app"]
	}
	for key, name := range map[string]string{"network-app": "korix-net-" + b.RunID, "network-control": "korix-control-" + b.RunID} {
		digest, err := dockercli.ResetNetworkDigest(ctx, b.Exec, name, b.RunID)
		if err != nil {
			return nil, err
		}
		out[key] = digest
	}
	return out, nil
}
