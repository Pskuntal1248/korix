package graphbackend

import (
	"context"
	"errors"
)

// Read only compiled writable non-secret keys, never all image/host environment.
func (b *Backend) GetServiceEnv(c context.Context, id, key string) (string, error) {
	be := b.services[id]
	if be == nil || !b.serviceEnvKeys[id][key] {
		return "", errors.New("service environment outside declared keys")
	}
	values, e := be.Env(c)
	if e != nil {
		return "", e
	}
	v, ok := values[key]
	if !ok {
		return "", errors.New("existing environment value required")
	}
	return v, nil
}
func (b *Backend) GetServiceConfig(c context.Context, id, key string) (string, error) {
	if b.configPlan == nil || id != b.configPlan.Config.Service || !b.configKeys[key] {
		return "", errors.New("config outside declared keys")
	}
	values, e := b.configOperation(c, "read", "", "")
	if e != nil {
		return "", e
	}
	v, ok := values[key]
	if !ok {
		return "", errors.New("existing config value required")
	}
	return v, nil
}
