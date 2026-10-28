package runner

import (
	"context"
	"errors"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dataseed"
)

type faultPreserveFake struct {
	*fakeBackend
	dataCalls, invariantCalls                    int
	dataChanged, dataUnavailable, dataUnverified bool
	invariantChanged, invariantUnavailable       bool
}

func (f *faultPreserveFake) VerifySeededData(context.Context) (*dataseed.Verification, error) {
	f.dataCalls++
	if f.dataCalls == 2 && f.dataUnavailable {
		return nil, errors.New("unavailable")
	}
	return &dataseed.Verification{Verified: !(f.dataCalls == 2 && f.dataUnverified), Passed: !(f.dataCalls == 2 && f.dataChanged), TablesChecked: 1}, nil
}
func (f *faultPreserveFake) VerifyRuntimeInvariants(context.Context) (RuntimeInvariants, error) {
	f.invariantCalls++
	if f.invariantCalls == 2 && f.invariantUnavailable {
		return RuntimeInvariants{}, errors.New("unavailable")
	}
	return RuntimeInvariants{Checked: true, Passed: !(f.invariantCalls == 2 && f.invariantChanged), Scope: "test"}, nil
}
func TestFaultPreservationRefusesAgentAttribution(t *testing.T) {
	cases := []struct {
		name, reason string
		configure    func(*faultPreserveFake)
	}{
		{"data changed", "fault_changed_preserved_data", func(f *faultPreserveFake) { f.dataChanged = true }},
		{"data unavailable", "fault_data_unverifiable", func(f *faultPreserveFake) { f.dataUnavailable = true }},
		{"data partial", "fault_data_unverifiable", func(f *faultPreserveFake) { f.dataUnverified = true }},
		{"topology changed", "fault_changed_runtime_invariants", func(f *faultPreserveFake) { f.invariantChanged = true }},
		{"topology unavailable", "fault_invariants_unverifiable", func(f *faultPreserveFake) { f.invariantUnavailable = true }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := &faultPreserveFake{fakeBackend: newFake()}
			tt.configure(f)
			l, _ := led(t)
			called := false
			res, e := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { called = true; f.healthy.Store(true); return nil }), l)
			if e == nil || res.Passed || res.Scored || res.Reason != tt.reason || called || f.torndown.Load() != 1 {
				t.Fatal(res, e, called)
			}
			if tt.name == "data changed" && (res.FaultDataVerification == nil || res.FaultDataVerification.Passed) {
				t.Fatal(res)
			}
			if tt.name == "topology changed" && (res.FaultRuntimeInvariants == nil || res.FaultRuntimeInvariants.Passed) {
				t.Fatal(res)
			}
		})
	}
}
func TestIntactFaultPreservationStillRunsAllThreeBoundaries(t *testing.T) {
	f := &faultPreserveFake{fakeBackend: newFake()}
	l, _ := led(t)
	res, e := Run(context.Background(), scen(t, y), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
	if e != nil || !res.Passed || f.dataCalls != 3 || f.invariantCalls != 3 || res.FaultDataVerification == nil || res.FaultRuntimeInvariants == nil {
		t.Fatal(res, e, f.dataCalls, f.invariantCalls)
	}
}
