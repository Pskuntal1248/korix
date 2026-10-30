package dockerbackend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

func TestFaultSettlingAcceptsFailedReadinessWithoutRepairing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	b := &Backend{env: &checks.Env{BaseURL: srv.URL}, Poll: time.Millisecond}
	s := scn("x")
	s.App.Health.Within.Duration = 20 * time.Millisecond
	if e := b.WaitFaultSettled(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	if e := b.WaitHealthy(context.Background(), s); e == nil {
		t.Fatal("repair readiness must still be strict")
	}
}
func TestFaultSettlingUnavailableIsSymptomButParentCancelIsNot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { c, _, _ := w.(http.Hijacker).Hijack(); c.Close() }))
	defer srv.Close()
	s := &scenario.Scenario{App: scenario.App{Health: scenario.Health{Path: "/", Within: scenario.Duration{Duration: 5 * time.Millisecond}}}}
	b := &Backend{env: &checks.Env{BaseURL: srv.URL}, Poll: time.Millisecond}
	if e := b.WaitFaultSettled(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := b.WaitFaultSettled(ctx, s); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	b.env.Stopped = func(context.Context) (string, bool, error) { return "", false, errors.New("daemon unavailable") }
	if e := b.WaitFaultSettled(context.Background(), s); e == nil {
		t.Fatal("unknown state accepted")
	}
	b.env.Stopped = func(context.Context) (string, bool, error) { return "", true, nil }
	if e := b.WaitFaultSettled(context.Background(), s); e != nil {
		t.Fatal(e)
	}
}
