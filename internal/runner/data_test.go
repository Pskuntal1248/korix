package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"testing"
)

type directDataFake struct {
	*fakeBackend
	calls                int
	changed, unavailable bool
}

func (f *directDataFake) VerifySeededData(context.Context) (*dataseed.Verification, error) {
	f.calls++
	if f.calls > 2 && f.unavailable {
		return nil, errors.New("unavailable")
	}
	return &dataseed.Verification{Verified: true, Passed: !(f.calls > 2 && f.changed), TablesChecked: 1}, nil
}
func TestHealthyHTTPDoesNotMaskChangedDatabase(t *testing.T) {
	for _, mode := range []string{"intact", "changed", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			f := &directDataFake{fakeBackend: newFake(), changed: mode == "changed", unavailable: mode == "unavailable"}
			l, _ := led(t)
			res, e := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
			if mode == "intact" {
				if e != nil || !res.Passed || res.DataVerification == nil {
					t.Fatal(res, e)
				}
			} else if mode == "changed" {
				if e == nil || res.Passed || !res.Scored || res.Reason != "seeded_data_changed" {
					t.Fatal(res, e)
				}
			} else {
				if e == nil || res.Passed || res.Scored || res.Reason != "data_verification_unavailable" {
					t.Fatal(res, e)
				}
			}
			if f.torndown.Load() != 1 {
				t.Fatal("teardown skipped")
			}
		})
	}
}
