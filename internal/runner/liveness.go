package runner

import (
	"context"
	"errors"
)

type ServiceLiveness struct {
	Verified        bool     `json:"verified"`
	Passed          bool     `json:"passed"`
	ServicesChecked int      `json:"services_checked"`
	Stopped         []string `json:"stopped,omitempty"`
}

func verifyServiceLiveness(c context.Context, b Backend) (*ServiceLiveness, error) {
	if v, ok := b.(interface {
		VerifyServiceLiveness(context.Context) (ServiceLiveness, error)
	}); ok {
		r, e := v.VerifyServiceLiveness(c)
		if e != nil {
			return &r, e
		}
		if !r.Verified {
			return &r, errors.New("service liveness not verified")
		}
		return &r, nil
	}
	return nil, nil
}
