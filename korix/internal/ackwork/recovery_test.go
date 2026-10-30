package ackwork

import (
	"strings"
	"testing"
	"time"
)

func TestInspectReceiptRecoveryNeverInfersDataOrRetries(t *testing.T) {
	hash := strings.Repeat("a", 64)
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	intent := Event{Sequence: 1, State: "intent", RequestSHA256: hash, Wall: stamp}
	ack := intent
	ack.State = "acknowledged"
	for _, tc := range []struct {
		events  []Event
		state   string
		n       int
		pending bool
	}{{nil, "not_started", 0, false}, {[]Event{intent}, "request_outcome_uncertain", 0, true}, {[]Event{intent, ack}, "partial_receipts_backing_unverified", 1, false}} {
		got, e := InspectRecovery(2, hash, tc.events)
		if e != nil || got.State != tc.state || got.Acknowledged != tc.n || got.OutcomeUncertain != tc.pending || got.ResumeAllowed || got.RetryAllowed || got.BackingDataVerified || !got.JournalVerified {
			t.Fatal(got, e)
		}
	}
	v, e := InspectRecovery(1, hash, []Event{intent, ack})
	if e != nil || v.State != "receipts_complete_backing_unverified" || v.BackingDataVerified {
		t.Fatal(v, e)
	}
	bad := intent
	bad.Sequence = 2
	wrong := ack
	wrong.RequestSHA256 = strings.Repeat("b", 64)
	old := ack
	old.Wall = "2020-01-01T00:00:00Z"
	for _, events := range [][]Event{{ack}, {bad}, {intent, intent}, {intent, wrong}, {intent, old}, {intent, ack, intent}} {
		if _, e := InspectRecovery(2, hash, events); e == nil {
			t.Fatal("invalid receipt accepted", events)
		}
	}
	if _, e := InspectRecovery(1, "invalid", nil); e == nil {
		t.Fatal("unbound fixture accepted")
	}
}
