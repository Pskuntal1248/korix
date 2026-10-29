package main

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/runner"
)

type measurementMemoryKey struct{}

// Only bootstrap's measurement path attaches this cap. It limits the app
// runtime container, NOT image pulls, builder processes, disk or host memory.
func applyMeasurementMemory(ctx context.Context, be runner.Backend) error {
	mib, _ := ctx.Value(measurementMemoryKey{}).(int64)
	if mib == 0 {
		return nil
	}
	if mib < 6 || mib > 1<<20 {
		return errors.New("measurement app memory cap outside supported6MiB..1TiB range")
	}
	if b, ok := be.(*dockerbackend.Backend); ok {
		b.MemoryMB = int(mib)
		return nil
	}
	if b, ok := be.(interface{ SetMeasurementMemory(int64) error }); ok {
		return b.SetMeasurementMemory(mib)
	}
	return errors.New("backend cannot enforce measurement app runtime memory cap")
}
