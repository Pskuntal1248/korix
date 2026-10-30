package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ReadResetTopology is selected actual container topology/resource evidence.
// It does not establish named-volume contents or whole-network policy.
func (b *Backend) ReadResetTopology(ctx context.Context) (map[string]string, error) {
	if b.name == "" || b.base.Image == "" {
		return nil, errors.New("reset topology unavailable before setup")
	}
	// Name alone is not ownership evidence. Configuration readback checks
	// actual fresh run/managed/app labels before topology is accepted.
	if _, err := dockercli.ResetConfigDigest(ctx, b.Exec, b.name, b.RunID); err != nil {
		return nil, err
	}
	digest, err := dockercli.ResetTopologyDigest(ctx, b.Exec, b.name, b.RunID)
	if err != nil {
		return nil, err
	}
	out := map[string]string{"app": digest}
	if b.NetworkOverride != "" {
		return out, nil
	} // graph independently checks both networks
	network, err := dockercli.ResetNetworkDigest(ctx, b.Exec, "korix-net-"+b.RunID, b.RunID)
	if err != nil {
		return nil, err
	}
	out["network-app"] = network
	return out, nil
}
