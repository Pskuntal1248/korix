package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
)

func (b *Backend) ConfigureSource(p sourcerepair.Plan, dir string, sink func(sourcerepair.Event) error) error {
	if p.Config.Service == "" || p.SHA256 == "" || sink == nil {
		return errors.New("graph source contract required")
	}
	b.sourcePlan = &p
	b.sourceDir = dir
	b.sourceSink = sink
	return nil
}
func (b *Backend) PinSourceFault(sha string) { b.sourceFaultSHA = sha }
func (b *Backend) sourceService() (*dockerbackend.Backend, error) {
	if b.sourcePlan == nil || b.services[b.sourcePlan.Config.Service] == nil {
		return nil, errors.New("source service unavailable")
	}
	return b.services[b.sourcePlan.Config.Service], nil
}
func (b *Backend) ReadSource(c context.Context, path string) (string, error) {
	be, e := b.sourceService()
	if e != nil {
		return "", e
	}
	return be.ReadSource(c, path)
}
func (b *Backend) WriteSource(c context.Context, path, content string) (string, error) {
	be, e := b.sourceService()
	if e != nil {
		return "", e
	}
	return be.WriteSource(c, path, content)
}
func (b *Backend) RebuildApp(c context.Context) (string, error) {
	be, e := b.sourceService()
	if e != nil {
		return "", e
	}
	return be.RebuildApp(c)
}
func (b *Backend) SourceRepairSummary() *sourcerepair.Summary {
	if b.sourcePlan == nil {
		return nil
	}
	be, e := b.sourceService()
	if e != nil {
		return &sourcerepair.Summary{Configured: true}
	}
	return be.SourceRepairSummary()
}
