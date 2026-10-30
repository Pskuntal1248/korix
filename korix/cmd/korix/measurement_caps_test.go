package main

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"testing"
)

func TestMeasurementRuntimeCapIsExplicitAndBounded(t *testing.T) {
	b := dockerbackend.NewOS("test-cap", ".")
	ctx := context.WithValue(context.Background(), measurementMemoryKey{}, int64(1024))
	if err := applyMeasurementMemory(ctx, b); err != nil || b.MemoryMB != 1024 {
		t.Fatalf("cap not attached: %v %+v", err, b)
	}
	ctx = context.WithValue(context.Background(), measurementMemoryKey{}, int64(2))
	if applyMeasurementMemory(ctx, b) == nil {
		t.Fatal("invalid cap must refuse")
	}
}
