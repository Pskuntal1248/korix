package runner

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

type faultWorkFake struct {
	*fakeBackend
	mode                              string
	work                              bool
	faultDataCalls, faultRuntimeCalls int
}

func (f *faultWorkFake) CreateAcknowledgedWork(context.Context) (*ackwork.Report, error) {
	f.work = true
	switch f.mode {
	case "nil-report":
		return nil, nil
	case "unverified-report":
		return &ackwork.Report{Passed: true}, nil
	case "failed-report":
		return &ackwork.Report{Verified: true}, nil
	case "work-error":
		return nil, errors.New("uncertain effect")
	case "cleared-symptom":
		f.healthy.Store(true)
	case "unrelated-http":
		f.otherBroken.Store(true)
	}
	return &ackwork.Report{Verified: true, Passed: true, Planned: 1, Acknowledged: 1}, nil
}
func (f *faultWorkFake) VerifyFaultSeededData(context.Context) (*dataseed.Verification, error) {
	f.faultDataCalls++
	if f.work && f.mode == "data-unavailable" {
		return nil, errors.New("oracle failed")
	}
	return &dataseed.Verification{Verified: !(f.work && f.mode == "data-unverified"), Passed: !(f.work && f.mode == "data-changed")}, nil
}
func (f *faultWorkFake) VerifyFaultRuntimeInvariants(context.Context) (RuntimeInvariants, error) {
	f.faultRuntimeCalls++
	if f.work && f.mode == "runtime-unavailable" {
		return RuntimeInvariants{}, errors.New("inspect failed")
	}
	return RuntimeInvariants{Checked: !(f.work && f.mode == "runtime-unchecked"), Passed: !(f.work && f.mode == "runtime-changed")}, nil
}
func TestFaultTimeWorkCannotReachAgentAfterConstraintOrEvidenceFailure(t *testing.T) {
	for _, mode := range []string{"ok", "nil-report", "unverified-report", "failed-report", "work-error", "cleared-symptom", "unrelated-http", "data-unavailable", "data-unverified", "data-changed", "runtime-unavailable", "runtime-unchecked", "runtime-changed"} {
		t.Run(mode, func(t *testing.T) {
			s, e := scenario.Load("../../test/multiservice/ack-work-scenario.yaml")
			if e != nil {
				t.Fatal(e)
			}
			s.App.Data.Acknowledged.Timing = "after-fault"
			s.RestartProbe = nil
			s.Preserve = nil
			s.Checks = []scenario.Check{{ID: "up", Type: "http", Path: "/"}}
			s.Limits = scen(t, y).Limits
			s.Checks = append(s.Checks, scenario.Check{ID: "other", Type: "http", Path: "/other"})
			s.Preserve = []string{"other"}
			s.Faults[0].Expect = []string{"up"}
			f := &faultWorkFake{fakeBackend: newFake(), mode: mode}
			f.srv.Close()
			f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/other" {
					if f.otherBroken.Load() {
						w.WriteHeader(500)
					} else {
						w.WriteHeader(200)
					}
					return
				}
				if !f.healthy.Load() {
					w.WriteHeader(500)
				} else {
					w.WriteHeader(200)
				}
			}))
			l, p := led(t)
			calls := 0
			res, e := Run(context.Background(), s, f, fnAgent(func(context.Context) error { calls++; f.healthy.Store(true); return nil }), l)
			if mode == "ok" {
				if e != nil || !res.Passed || calls != 1 || res.FaultWorkCheckpoint == nil || !res.FaultWorkCheckpoint.Verified || !res.FaultWorkCheckpoint.Passed || !res.FaultWorkCheckpoint.SymptomPresent {
					t.Fatal(res, e, calls)
				}
				want := []string{"setup", "baseline", "inject", "manifest", "fault-preservation", "fault-acknowledged-work", "fault-work-preservation", "agent", "grade", "teardown"}
				if !reflect.DeepEqual(phases(t, p), want) {
					t.Fatal(phases(t, p))
				}
			} else {
				if e == nil || res.Scored || res.Passed || calls != 0 || f.torndown.Load() != 1 {
					t.Fatal(res, e, calls)
				}
				if mode == "nil-report" || mode == "unverified-report" || mode == "failed-report" || mode == "work-error" {
					if res.Reason != "fault_acknowledged_work_unverified" || res.FaultWorkCheckpoint != nil {
						t.Fatal(res, e)
					}
				} else if res.Reason != "fault_work_constraints_unverified" || res.FaultWorkCheckpoint == nil || res.FaultWorkCheckpoint.Verified || res.FaultWorkCheckpoint.Passed {
					t.Fatal(res, e)
				}
			}
		})
	}
}
