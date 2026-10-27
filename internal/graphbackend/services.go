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
