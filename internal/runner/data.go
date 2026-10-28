package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
)

type dataBackend interface {
	VerifySeededData(context.Context) (*dataseed.Verification, error)
}

func verifySeededData(ctx context.Context, b Backend) (*dataseed.Verification, error) {
	if v, ok := b.(dataBackend); ok {
		out, err := v.VerifySeededData(ctx)
		if err != nil {
			return nil, err
		}
		if out != nil && !out.Verified {
			return nil, errors.New("seeded data was not verified")
		}
		return out, nil
	}
	return nil, nil
}
