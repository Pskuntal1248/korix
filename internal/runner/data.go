package runner

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/dataseed"
)

type dataBackend interface {
	VerifySeededData(context.Context) (*dataseed.Verification, error)
}

func verifySeededData(ctx context.Context, b Backend) (*dataseed.Verification, error) {
	if v, ok := b.(dataBackend); ok {
		return v.VerifySeededData(ctx)
	}
	return nil, nil
}
