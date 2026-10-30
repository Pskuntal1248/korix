package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/workload"
)

type RestartProbeReport struct {
	BeforeReadiness  *ServiceReadiness      `json:"before_readiness,omitempty"`
	BeforeLiveness   *ServiceLiveness       `json:"before_liveness,omitempty"`
	Services         []string               `json:"services"`
	Restarted        []string               `json:"restarted"`
	Verified         bool                   `json:"verified"`
	Passed           bool                   `json:"passed"`
	BeforeWorkload   *workload.Report       `json:"before_workload,omitempty"`
	BeforeVerdict    *checks.Verdict        `json:"before_verdict"`
	BeforeData       *dataseed.Verification `json:"before_data,omitempty"`
	BeforeInvariants *RuntimeInvariants     `json:"before_invariants,omitempty"`
}

func restartProbeService(c context.Context, b Backend, id string) error {
	if v, ok := b.(interface {
		RestartService(context.Context, string) (string, error)
	}); ok {
		_, e := v.RestartService(c, id)
		return e
	}
	if id == "app" {
		if v, ok := b.(interface {
			RestartApp(context.Context) (string, error)
		}); ok {
			_, e := v.RestartApp(c)
			return e
		}
	}
	return errors.New("declared restart probe unavailable")
}
