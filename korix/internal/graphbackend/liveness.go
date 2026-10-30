package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/runner"
)

func (b *Backend) VerifyServiceLiveness(c context.Context) (runner.ServiceLiveness, error) {
	r := runner.ServiceLiveness{}
	passed := true
	if len(b.order) == 0 {
		return r, errors.New("graph liveness before setup")
	}
	for _, id := range b.order {
		be := b.services[id]
		if be == nil {
			return r, errors.New("declared service missing")
		}
		one, e := be.VerifyServiceLiveness(c)
		if e != nil || !one.Verified {
			return r, errors.New("declared service running state unavailable")
		}
		r.ServicesChecked++
		if !one.Passed {
			passed = false
			r.Stopped = append(r.Stopped, id)
		}
	}
	r.Verified = true
	r.Passed = passed
	return r, nil
}
