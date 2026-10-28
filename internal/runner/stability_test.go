package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"strings"
	"testing"
	"time"
)

type stabilityBackend struct {
	active bool
	*fakeBackend
	mode                       string
	live, data, runtime, ready int
}

func (b *stabilityBackend) VerifyServiceLiveness(context.Context) (ServiceLiveness, error) {
	b.live++
	return ServiceLiveness{Verified: true, Passed: !(b.active && b.mode == "stopped"), ServicesChecked: 2}, nil
}
func (b *stabilityBackend) VerifyServiceReadiness(context.Context) (ServiceReadiness, error) {
	b.ready++
	return ServiceReadiness{Verified: true, Passed: !(b.active && b.mode == "unready"), ServicesChecked: 2}, nil
}
func (b *stabilityBackend) VerifySeededData(context.Context) (*dataseed.Verification, error) {
	b.data++
	if b.active && b.mode == "data-unknown" {
		return nil, errors.New("oracle unavailable")
	}
	return &dataseed.Verification{Verified: true, Passed: !(b.active && b.mode == "data")}, nil
}
func (b *stabilityBackend) VerifyRuntimeInvariants(context.Context) (RuntimeInvariants, error) {
	b.runtime++
	return RuntimeInvariants{Checked: true, Passed: !(b.active && b.mode == "runtime")}, nil
}
func TestStabilityRechecksIndependentConstraintsAfterRepair(t *testing.T) {
	for _, mode := range []string{"ok", "http", "stopped", "unready", "data", "runtime", "data-unknown", "evidence"} {
		t.Run(mode, func(t *testing.T) {
			f := newFake()
			b := &stabilityBackend{fakeBackend: f, mode: mode}
			s := scen(t, y)
			s.Limits.Grade = scenario.Duration{Duration: 5 * time.Second}
			s.Stability = &scenario.Stability{Samples: 2, Interval: scenario.Duration{Duration: time.Second}}
			l, path := led(t)
			l.Observe(func(r ledger.Record) error {
				if r.Phase == "repair-stability" && r.Event == "start" {
					b.active = true
					b.live = 1
					b.ready = 1
					b.data = 1
					b.runtime = 1
					if mode == "http" {
						f.healthy.Store(false)
					}
				}
				if mode == "evidence" && r.Phase == "repair-stability-sample" {
					return errors.New("sink unavailable")
				}
				return nil
			})
			res, e := Run(context.Background(), s, b, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
			if res.Stability == nil || f.torndown.Load() != 1 {
				t.Fatal(res, e)
			}
			switch mode {
			case "ok":
				if e != nil || !res.Passed || !res.Stability.Verified || !res.Stability.Passed || res.Stability.Samples != 2 {
					t.Fatal(res, e)
				}
			case "data-unknown", "evidence":
				if e == nil || res.Passed || res.Scored || res.Stability.Verified || res.Reason != "repair_stability_unverifiable" {
					t.Fatal(res, e)
				}
			default:
				if e == nil || res.Passed || !res.Scored || !res.Stability.Verified || res.Stability.Passed || res.Reason != "repair_not_stable" || res.Stability.Samples != 1 {
					t.Fatal(res, e)
				}
			}
			records, e := ledger.Read(path)
			if e != nil {
				t.Fatal(e)
			}
			samples := 0
			for _, r := range records {
				if r.Phase == "repair-stability-sample" {
					samples++
				}
			}
			if mode != "evidence" && samples != res.Stability.Samples {
				t.Fatal("journal mismatch", samples, res.Stability)
			}
		})
	}
}
func TestStabilityCancellationKeepsPartialEvidenceAndCleanup(t *testing.T) {
	f := newFake()
	s := scen(t, y)
	s.Limits.Grade = scenario.Duration{Duration: 5 * time.Second}
	s.Stability = &scenario.Stability{Samples: 3, Interval: scenario.Duration{Duration: time.Second}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l, _ := led(t)
	l.Observe(func(r ledger.Record) error {
		if r.Phase == "repair-stability-sample" {
			cancel()
		}
		return nil
	})
	res, e := Run(ctx, s, f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
	if e == nil || res.Scored || res.Passed || res.Stability == nil || res.Stability.Samples != 1 || res.Stability.Verified || f.torndown.Load() != 1 {
		t.Fatal(res, e)
	}
}
func TestStabilityDoesNotRunOnFailedInitialRepair(t *testing.T) {
	f := newFake()
	s := scen(t, y)
	s.Limits.Grade = scenario.Duration{Duration: 5 * time.Second}
	s.Stability = &scenario.Stability{Samples: 2, Interval: scenario.Duration{Duration: time.Second}}
	l, _ := led(t)
	res, e := Run(context.Background(), s, f, fnAgent(func(context.Context) error { return nil }), l)
	if e != nil || res.Passed || res.Stability != nil || res.Reason != "checks_failed" {
		t.Fatal(res, e)
	}
}
func TestStabilityValidationBounds(t *testing.T) {
	for _, raw := range []string{"{samples: 1, interval: 1s}", "{samples: 11, interval: 1s}", "{samples: 2, interval: 1ms}", "{samples: 2, interval: 6s}", "{samples: 10, interval: 5s}"} {
		if ss, e := scenario.Parse(strings.NewReader(strings.Replace(y, "checks:", "stability: "+raw+"\nchecks:", 1))); e == nil && ss.Validate() == nil {
			t.Fatal(raw)
		}
	}
}

func TestStabilityDeadlineIsNotCompletedWindow(t *testing.T) {
	f := newFake()
	s := scen(t, y)
	s.Limits.Grade = scenario.Duration{Duration: 3 * time.Second}
	s.Stability = &scenario.Stability{Samples: 3, Interval: scenario.Duration{Duration: time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	l, _ := led(t)
	res, e := Run(ctx, s, f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
	if e == nil || res.Scored || res.Passed || res.Stability == nil || res.Stability.Verified || res.Stability.Samples != 1 || f.torndown.Load() != 1 {
		t.Fatal(res, e)
	}
}
