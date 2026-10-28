package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/failure"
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
	if b.postgresPlan != nil {
		b.postgresPlan.Prepared = p.Combined
	} else {
		b.dataPlan.Prepared = p.Combined
	}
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

// StartAcknowledgedWork snapshots only the controller-selected loopback address.
// The writer never touches backend plans or evidence used by agent actions.
func (b *Backend) StartAcknowledgedWork(c context.Context) (*ackwork.Pending, error) {
	if b.ackPlan == nil || b.ackPlan.Config.Timing != "during-repair" || b.ackStarted || b.AckSink == nil {
		return nil, errors.New("during-repair work unavailable or already started")
	}
	env := b.CheckEnv()
	if env == nil {
		return nil, errors.New("app endpoint unavailable")
	}
	b.ackStarted = true
	return ackwork.Start(c, *b.ackPlan, env.BaseURL, b.AckSink), nil
}

// ReconcileAcknowledgedWork is called only after the writer has joined.
func (b *Backend) ReconcileAcknowledgedWork(c context.Context, r *ackwork.Report) error {
	if b.ackPlan == nil || !b.ackStarted || r == nil || r.Acknowledged != b.ackPlan.Rows {
		return errors.New("accepted work incomplete")
	}
	// Bind every persisted intent/receipt before extending the independent oracle.
	copyReport := *r
	copyReport.Verified = true
	copyReport.Passed = true
	if e := ackwork.ValidateReceipts(*b.ackPlan, copyReport); e != nil {
		return e
	}
	b.AckReport = r
	if b.postgresPlan != nil {
		b.postgresPlan.Prepared = b.ackPlan.Combined
	} else {
		b.dataPlan.Prepared = b.ackPlan.Combined
	}
	v, e := b.VerifySeededData(c)
	if e != nil {
		return e
	}
	r.Verified = v != nil && v.Verified
	r.Passed = r.Verified && v.Passed
	if !r.Passed {
		return failure.New(failure.App, "accepted_rows_changed", errors.New("accepted rows absent or changed after repair"))
	}
	return nil
}
