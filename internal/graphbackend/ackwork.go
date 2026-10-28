package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"time"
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

// CreateFreshWork runs once only after ordinary repair checks. Full backing
// contents and exact application readback must agree before restart grading.
func (b *Backend) CreateFreshWork(c context.Context) (*ackwork.Report, error) {
	p := b.ackPlan
	sink := b.AckSink
	if b.freshPlan != nil {
		if b.freshStarted || b.AckReport == nil || !b.AckReport.Passed {
			return nil, errors.New("original ACK proof and unused fresh plan required")
		}
		b.freshStarted = true
		p = b.freshPlan
		sink = b.FreshWriteSink
	} else {
		if p == nil || p.Config.Timing != "after-repair" || b.ackStarted {
			return nil, errors.New("unused fresh declaration required")
		}
		b.ackStarted = true
	}
	r, e := b.executeFreshWork(c, p, sink)
	if b.freshPlan != nil {
		b.freshReport = r
	} else {
		b.AckReport = r
	}
	return r, e
}
func (b *Backend) executeFreshWork(c context.Context, p *ackwork.Plan, sink func(ackwork.Event) error) (*ackwork.Report, error) {
	v, e := b.VerifySeededData(c)
	if e != nil || v == nil || !v.Verified {
		return nil, errors.New("fresh prewrite original contents unavailable")
	}
	if !v.Passed {
		return nil, failure.New(failure.App, "fresh_original_rows_changed", errors.New("original contents changed before fresh write"))
	}
	if b.postgresPlan != nil {
		absent, e := postgresdata.VerifyAbsentIdentities(c, p.Prepared, b.postgresSQL)
		if e != nil {
			return nil, e
		}
		if !absent {
			return nil, failure.New(failure.App, "fresh_identity_preexisting", errors.New("planned fresh identity already exists; no POST"))
		}
	} else {
		if _, e := b.replayAbsence(c); e != nil {
			return nil, e
		}
	}
	rValue, e := ackwork.Execute(c, *p, func() string {
		env := b.CheckEnv()
		if env == nil {
			return ""
		}
		return env.BaseURL
	}, sink)
	r := &rValue
	if e == nil {
		if b.postgresPlan != nil {
			b.postgresPlan.Prepared = p.Combined
		} else {
			b.dataPlan.Prepared = p.Combined
		}
		v, checkErr := b.VerifySeededData(c)
		if checkErr != nil {
			e = checkErr
		} else {
			r.Verified = v != nil && v.Verified
			r.Passed = r.Verified && v.Passed
			if !r.Passed {
				e = errors.New("fresh backing rows absent or changed")
			}
		}
	}
	if e != nil {
		if errors.Is(e, ackwork.ErrFreshWriteRejected) {
			return r, failure.New(failure.App, "fresh_write_rejected", e)
		}
		if r != nil && r.Verified && !r.Passed {
			return r, failure.New(failure.App, "fresh_rows_absent", e)
		}
		return r, e
	}
	env := b.CheckEnv()
	if env == nil {
		return r, errors.New("fresh read endpoint unavailable")
	}
	if e = ackwork.VerifyFreshRead(c, *p, env.BaseURL); e != nil {
		r.Passed = false
		return r, failure.New(failure.App, "fresh_application_read_failed", e)
	}
	if b.FreshSink == nil {
		return r, errors.New("fresh sink unavailable")
	}
	if e = b.FreshSink(ackwork.Event{State: "fresh_read_verified", Sequence: r.Acknowledged, RequestSHA256: p.SHA256, Wall: time.Now().UTC().Format(time.RFC3339Nano)}); e != nil {
		r.Passed = false
		return r, e
	}
	return r, nil
}

func (b *Backend) VerifyFreshWork(c context.Context) error {
	if b.freshPlan != nil {
		if b.freshReport == nil || !b.freshReport.Passed {
			return errors.New("fresh continuity incomplete")
		}
		env := b.CheckEnv()
		if env == nil {
			return errors.New("fresh endpoint unavailable")
		}
		if e := ackwork.VerifyFreshRead(c, *b.freshPlan, env.BaseURL); e != nil {
			return failure.New(failure.App, "fresh_application_read_failed", e)
		}
		return nil
	}

	if b.ackPlan == nil || b.ackPlan.Config.Timing != "after-repair" {
		return nil
	}
	if b.AckReport == nil || !b.AckReport.Passed {
		return errors.New("fresh work incomplete")
	}
	env := b.CheckEnv()
	if env == nil {
		return errors.New("fresh endpoint unavailable")
	}
	if e := ackwork.VerifyFreshRead(c, *b.ackPlan, env.BaseURL); e != nil {
		return failure.New(failure.App, "fresh_application_read_failed", e)
	}
	return nil
}
