package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/ackwork"
)

func (b *Backend) CreateAcknowledgedWork(c context.Context) (*ackwork.Report, error) {
	if b.ackPlan == nil {
		return nil, nil
	}
	if b.ackStarted {
		return b.AckReport, errors.New("ack work cannot be retried in this deployment")
	}
	b.ackStarted = true
	p := b.ackPlan
	r, e := ackwork.Execute(c, *p, func() string {
		v := b.CheckEnv()
		if v == nil {
			return ""
		}
		return v.BaseURL
	}, b.AckSink)
	b.AckReport = &r
	if e != nil {
		return &r, e
	}
	b.dataPlan.Prepared = p.Combined
	v, e := b.VerifySeededData(c)
	if e != nil {
		return &r, e
	}
	r.Verified = v != nil && v.Verified
	r.Passed = r.Verified && v.Passed
	if !r.Passed {
		return &r, errors.New("acknowledged application rows absent or changed")
	}
	return &r, nil
}
