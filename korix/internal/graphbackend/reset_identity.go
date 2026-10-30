package graphbackend

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ReadResetImages independently reads each service container through its
// backend. Keys distinguish service images from the single primary agent.
// Current observer containers and the pinned image used for ephemeral fixed
// helpers are included. Removed helpers cannot have live-container readback.
// This is image readback, not verification of source/data reset equivalence.
func (b *Backend) ReadResetImages(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.primary == nil || len(b.order) == 0 || len(b.services) != len(b.order) {
		return nil, errors.New("graph reset readback unavailable before complete setup")
	}
	if b.helperEvidenceError != nil {
		return nil, b.helperEvidenceError
	}
	out := map[string]string{}
	for _, id := range b.order {
		be := b.services[id]
		if be == nil {
			return nil, errors.New("reset service missing")
		}
		images, err := be.ReadResetImages(ctx)
		if err != nil {
			return nil, fmt.Errorf("service %s reset readback: %w", id, err)
		}
		key := "service-" + id
		if _, exists := out[key]; exists {
			return nil, errors.New("duplicate reset service")
		}
		out[key] = images["app"]
		if agent := images["agent"]; agent != "" {
			if be != b.primary || out["agent"] != "" {
				return nil, errors.New("unexpected reset agent image")
			}
			out["agent"] = agent
		}
	}

	if len(b.Images) != 0 || b.helperImageID != "" {
		if b.Exec == nil || b.helperImageID == "" {
			return nil, errors.New("graph helper reset identity unavailable")
		}
		helper, err := dockercli.ImageID(ctx, b.Exec, b.helperImageID)
		if err != nil || helper != b.helperImageID {
			return nil, errors.New("graph helper reset image unavailable")
		}
		seen := map[string]bool{}
		for _, image := range b.Images {
			if image.LocalID != helper {
				return nil, errors.New("graph helper inventory drift")
			}
			switch image.Role {
			case "observer":
				if b.services[image.Service] == nil || seen[image.Service] {
					return nil, errors.New("unexpected graph observer")
				}
				actual, err := dockercli.ContainerImage(ctx, b.Exec, "korix-relay-"+b.RunID+"-"+image.Service)
				if err != nil || actual != helper {
					return nil, errors.New("graph observer image drift")
				}
				seen[image.Service] = true
			case "data-seed", "data-oracle", "reset-data-oracle", "reset-config-oracle", "config-helper", "sqlite-recovery":
				// The helper is short-lived. Its next launch must use the pinned image.
			default:
				return nil, errors.New("uncovered graph helper role")
			}
		}
		if len(seen) != len(b.services) {
			return nil, errors.New("graph observer inventory incomplete")
		}
		out["helper"] = helper
	}
	return out, nil
}
