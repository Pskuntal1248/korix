package runner

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type liveFake struct {
	*fakeBackend
	mode  string
	calls int
}

func (f *liveFake) VerifyServiceLiveness(context.Context) (ServiceLiveness, error) {
	f.calls++
	r := ServiceLiveness{Verified: true, Passed: true, ServicesChecked: 2}
	if f.mode == "unknown" {
		return r, errors.New("unavailable")
	}
	if f.mode == "unchecked" {
		r.Verified = false
	}
	if f.mode == "stopped" || (f.mode == "restart-stopped" && f.calls > 1) {
		r.Passed = false
		r.Stopped = []string{"unused-dependency"}
	}
	return r, nil
}
func (f *liveFake) RestartApp(context.Context) (string, error) { return "restarted", nil }
func TestHealthyPrimaryCannotHideStoppedDeclaredService(t *testing.T) {
	for _, mode := range []string{"healthy", "stopped", "unknown", "unchecked", "restart-stopped"} {
		t.Run(mode, func(t *testing.T) {
			f := &liveFake{fakeBackend: newFake(), mode: mode}
			raw := y
			if mode == "restart-stopped" {
				raw = strings.Replace(y, "checks:", "restartProbe: [app]\nchecks:", 1)
			}
			l, _ := led(t)
			res, e := Run(context.Background(), scen(t, raw), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
			if mode == "healthy" {
				if e != nil || !res.Passed || res.ServiceLiveness == nil || !res.ServiceLiveness.Passed {
					t.Fatal(res, e)
				}
			} else {
				if e == nil || res.Passed || res.ServiceLiveness == nil {
					t.Fatal(res, e)
				}
				if mode == "stopped" && (res.Reason != "required_service_stopped" || !res.Scored) {
					t.Fatal(res, e)
				}
				if (mode == "unknown" || mode == "unchecked") && (res.Reason != "service_liveness_unverifiable" || res.Scored) {
					t.Fatal(res, e)
				}
				if mode == "restart-stopped" && (res.Reason != "repair_not_restart_resistant" || !res.Scored || res.RestartProbe == nil || !res.RestartProbe.Verified || res.RestartProbe.Passed || res.RestartProbe.BeforeLiveness == nil || !res.RestartProbe.BeforeLiveness.Passed) {
					t.Fatal(res, e)
				}
			}
			if f.torndown.Load() != 1 {
				t.Fatal("cleanup missing")
			}
		})
	}
}
