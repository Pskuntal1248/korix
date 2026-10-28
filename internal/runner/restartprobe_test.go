package runner

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type restartProbeFake struct {
	*fakeBackend
	mode  string
	calls int
}

func (f *restartProbeFake) RestartApp(c context.Context) (string, error) {
	f.calls++
	if f.mode == "unknown" {
		return "", errors.New("transport")
	}
	if f.mode == "transient" {
		f.healthy.Store(false)
	}
	return "restarted", nil
}
func TestRestartProbeSeparatesTemporaryRepairFromDurable(t *testing.T) {
	for _, mode := range []string{"durable", "transient", "unknown"} {
		f := &restartProbeFake{fakeBackend: newFake(), mode: mode}
		s := scen(t, strings.Replace(y, "checks:", "restartProbe: [app]\nchecks:", 1))
		l, _ := led(t)
		res, e := Run(context.Background(), s, f, fnAgent(func(context.Context) error { f.healthy.Store(true); return nil }), l)
		if f.calls != 1 || res.RestartProbe == nil || !res.RestartProbe.BeforeVerdict.Passed || f.torndown.Load() != 1 {
			t.Fatal(res, e)
		}
		if mode == "durable" && (e != nil || !res.Passed || !res.RestartProbe.Passed || !res.RestartProbe.Verified) {
			t.Fatal(res, e)
		}
		if mode == "transient" && (e == nil || res.Passed || !res.Scored || res.Reason != "repair_not_restart_resistant" || !res.RestartProbe.Verified || res.RestartProbe.Passed || res.Verdict.Passed) {
			t.Fatal(res, e)
		}
		if mode == "unknown" && (e == nil || res.Passed || res.Scored || res.Reason != "restart_probe_unverifiable" || res.RestartProbe.Verified) {
			t.Fatal(res, e)
		}
	}
}
func TestFailingRepairDoesNotRestart(t *testing.T) {
	f := &restartProbeFake{fakeBackend: newFake()}
	s := scen(t, strings.Replace(y, "checks:", "restartProbe: [app]\nchecks:", 1))
	l, _ := led(t)
	res, _ := Run(context.Background(), s, f, fnAgent(func(context.Context) error { return nil }), l)
	if f.calls != 0 || res.RestartProbe != nil {
		t.Fatal(res)
	}
}
