package ackwork

import (
	"encoding/hex"
	"errors"
	"time"
)

// Recovery classifies recorded transport receipts, never backing data or a grade.
// A lone intent may have committed remotely. It must never trigger a retry.
type Recovery struct {
	JournalVerified     bool   `json:"journal_verified"`
	Planned             int    `json:"planned"`
	Acknowledged        int    `json:"acknowledged"`
	PendingSequence     int    `json:"pending_sequence,omitempty"`
	State               string `json:"state"`
	OutcomeUncertain    bool   `json:"outcome_uncertain"`
	BackingDataVerified bool   `json:"backing_data_verified"`
	ResumeAllowed       bool   `json:"resume_allowed"`
	RetryAllowed        bool   `json:"retry_allowed"`
}

func digestOK(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && hex.EncodeToString(b) == s
}
func InspectRecovery(rows int, fixtureSHA256 string, events []Event) (Recovery, error) {
	out := Recovery{Planned: rows, State: "not_started"}
	if rows < 1 || rows > 10 || !digestOK(fixtureSHA256) || len(events) > 2*rows {
		return out, errors.New("invalid recorded acknowledged-work contract")
	}
	var pending *Event
	seen := map[string]bool{}
	var last time.Time
	for i := range events {
		v := events[i]
		wall, e := time.Parse(time.RFC3339Nano, v.Wall)
		if e != nil || !digestOK(v.RequestSHA256) || wall.Before(last) {
			return out, errors.New("invalid acknowledged receipt shape or time order")
		}
		last = wall
		if pending == nil {
			if v.State != "intent" || v.Sequence != out.Acknowledged+1 || v.Sequence > rows || seen[v.RequestSHA256] {
				return out, errors.New("invalid acknowledged request intent order")
			}
			pending = &events[i]
			seen[v.RequestSHA256] = true
		} else {
			if v.State != "acknowledged" || v.Sequence != pending.Sequence || v.RequestSHA256 != pending.RequestSHA256 {
				return out, errors.New("invalid acknowledged request receipt binding")
			}
			out.Acknowledged++
			pending = nil
		}
	}
	out.JournalVerified = true
	switch {
	case pending != nil:
		out.State = "request_outcome_uncertain"
		out.PendingSequence = pending.Sequence
		out.OutcomeUncertain = true
	case out.Acknowledged == rows:
		out.State = "receipts_complete_backing_unverified"
	case out.Acknowledged > 0:
		out.State = "partial_receipts_backing_unverified"
	}
	return out, nil
}
