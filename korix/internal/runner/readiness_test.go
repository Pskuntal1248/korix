package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type readyFake struct {
	*fakeBackend
	mode  string
	calls int
}

func (f *readyFake) VerifyServiceReadiness(context.Context) (ServiceReadiness, error) {
	f.calls++
	r := ServiceReadiness{Verified: true, Passed: true, ServicesChecked: 2}
	if f.mode == "unknown" {
		return r, errors.New("unavailable")
	}
	if f.mode == "unchecked" {
		r.Verified = false
	}
	if f.mode == "stopped" || (f.mode == "restart-stopped" && f.calls > 1) {
		r.Passed = false
		r.Unready = []string{"unused-dependency"}
	}
	return r, nil
}
func (f *readyFake) RestartApp(context.Context) (string, error) { return "restarted", nil }
func TestHealthyPrimaryCannotHideUnreadyDeclaredService(t *testing.T) {
	for _, mode := range []string{"healthy", "stopped", "unknown", "unchecked", "restart-stopped"} {
		t.Run(mode, func(t *testing.T) {
			f := &readyFake{fakeBackend: newFake(), mode: mode}
			raw := y
			if mode == "restart-stopped" {
				raw = strings.Replace(y, "checks:", "restartProbe: [app]\nchecks:", 1)
			}
			l, _ := led(t)
			res, e := Run(context.Background(), scen(t, raw), f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
			if mode == "healthy" {
				raw, err := json.Marshal(res)
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(t.TempDir(), "result.json")
				if err = os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
				raw, err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var reopened Result
				if err = json.Unmarshal(raw, &reopened); err != nil || reopened.ServiceReadiness == nil || !reopened.ServiceReadiness.Verified || !reopened.ServiceReadiness.Passed {
					t.Fatal(reopened, err)
				}
				if e != nil || !res.Passed || res.ServiceReadiness == nil || !res.ServiceReadiness.Passed {
					t.Fatal(res, e)
				}
			} else {
				if e == nil || res.Passed || res.ServiceReadiness == nil {
					t.Fatal(res, e)
				}
				if mode == "stopped" && (res.Reason != "required_service_unready" || !res.Scored) {
					t.Fatal(res, e)
				}
				if (mode == "unknown" || mode == "unchecked") && (res.Reason != "service_readiness_unverifiable" || res.Scored) {
					t.Fatal(res, e)
				}
				if mode == "restart-stopped" && (res.Reason != "repair_not_restart_resistant" || !res.Scored || res.RestartProbe == nil || !res.RestartProbe.Verified || res.RestartProbe.Passed || res.RestartProbe.BeforeReadiness == nil || !res.RestartProbe.BeforeReadiness.Passed) {
					t.Fatal(res, e)
				}
			}
			if f.torndown.Load() != 1 {
				t.Fatal("cleanup missing")
			}
		})
	}
}
