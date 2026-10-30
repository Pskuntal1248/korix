package graphbackend

import (
	"context"
	"errors"
)

// Graph selection is by compiled service identity, never container names.
func (b *Backend) ServiceStatus(c context.Context, id string) (string, error) {
	be := b.services[id]
	if be == nil {
		return "", errors.New("service outside graph")
	}
	return be.ServiceStatus(c)
}
func (b *Backend) RestartService(c context.Context, id string) (string, error) {
	be := b.services[id]
	if be == nil {
		return "", errors.New("service outside graph")
	}
	note, e := be.RestartApp(c)
	if e != nil {
		return "", e
	}
	if e = be.WaitHealthy(c, b.readiness[id]); e != nil {
		return "", e
	}
	return note, nil
}

func (b *Backend) ServiceLogs(c context.Context, id string) (string, error) {
	be := b.services[id]
	if be == nil {
		return "", errors.New("service outside graph")
	}
	return be.ServiceLogs(c)
}

// Scoped config repair delegates to confirmed recreate, retaining other config,
// the selected local image ID and run volumes.
func (b *Backend) SetServiceEnv(c context.Context, id, key, value string) (string, error) {
	be := b.services[id]
	if be == nil || !b.serviceEnvKeys[id][key] {
		return "", errors.New("service config outside write scope")
	}
	note, e := be.SetEnv(c, key, value)
	if e != nil {
		return "", e
	}
	if e = be.WaitHealthy(c, b.readiness[id]); e != nil {
		return "", errors.New("service post-repair readiness unconfirmed")
	}
	return note, nil
}

// ServiceHTTPGet resolves a compiled service identity, never a caller URL.
func (b *Backend) ServiceHTTPGet(c context.Context, id, path string) (string, error) {
	be := b.services[id]
	if be == nil {
		return "", errors.New("service outside graph")
	}
	if b.readiness[id] != nil && b.readiness[id].App.Health.TCP {
		return "", errors.New("service has TCP readiness, HTTP observation unsupported")
	}
	return be.HTTPGet(c, path)
}
