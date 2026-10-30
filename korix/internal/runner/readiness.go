package runner

import (
	"context"
	"errors"
)

// Independent point-in-time declared transport/HTTP readiness, not business or
// protocol correctness, replicas, continuous availability or actor attribution.
type ServiceReadiness struct {
	Verified        bool     `json:"verified"`
	Passed          bool     `json:"passed"`
	ServicesChecked int      `json:"services_checked"`
	Unready         []string `json:"unready,omitempty"`
}

func verifyServiceReadiness(c context.Context, b Backend) (*ServiceReadiness, error) {
	if v, ok := b.(interface {
		VerifyServiceReadiness(context.Context) (ServiceReadiness, error)
	}); ok {
		r, e := v.VerifyServiceReadiness(c)
		if e != nil {
			return &r, e
		}
		if !r.Verified {
			return &r, errors.New("service readiness not verified")
		}
		return &r, nil
	}
	return nil, nil
}
