package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPreservationRejectsFaultCollateralAndFakeFix(t *testing.T) {
	for _, collateral := range []bool{true, false} {
		name := "fake-fix"
		if collateral {
			name = "fault-collateral"
		}
		t.Run(name, func(t *testing.T) {
			f := newFake()
			f.srv.Close()
			f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/other" {
					if f.otherBroken.Load() {
						w.WriteHeader(500)
					}
					return
				}
				if !f.healthy.Load() {
					w.WriteHeader(500)
				}
			}))
			f.breakOther = collateral
			input := strings.Replace(y, "checks:", "preserve: [other]\nchecks:", 1)
			input = strings.Replace(input, "limits:", "  - {id: other, type: http, path: /other}\nlimits:", 1)
			l, _ := led(t)
			ran := false
			res, err := Run(context.Background(), scen(t, input), f, fnAgent(func(context.Context) error { ran = true; f.healthy.Store(true); f.otherBroken.Store(true); return nil }), l)
			if collateral {
				if err == nil || res.Scored || ran || res.Reason != "fault_broke_preserved_behavior" {
					t.Fatalf("wrong preagent attribution %+v %v ran%v", res, err, ran)
				}
			} else {
				if err == nil || !res.Scored || res.Passed || !ran || res.Reason != "preserved_behavior_broken" {
					t.Fatalf("fake fix accepted %+v %v", res, err)
				}
			}
			if f.torndown.Load() != 1 {
				t.Fatal("cleanup missed")
			}
		})
	}
}
