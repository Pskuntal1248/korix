package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/runner"
)

func (b *Backend) VerifyServiceReadiness(c context.Context) (runner.ServiceReadiness, error) {
	r := runner.ServiceReadiness{Passed: true}
	if len(b.order) == 0 {
		r.Passed = false
		return r, errors.New("readiness before setup")
	}
	for _, id := range b.order {
		be := b.services[id]
		if be == nil {
			r.Passed = false
			return r, errors.New("declared service missing")
		}
		v, e := be.VerifyServiceReadiness(c)
		if e != nil || !v.Verified {
			r.Passed = false
			return r, errors.New("declared readiness unavailable")
		}
		r.ServicesChecked++
		if !v.Passed {
			r.Passed = false
			r.Unready = append(r.Unready, id)
		}
	}
	r.Verified = true
	return r, nil
}
