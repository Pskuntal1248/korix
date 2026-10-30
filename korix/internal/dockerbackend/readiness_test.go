package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeclaredReadinessSeparatesAppAndObserverFailure(t *testing.T) {
	for _, mode := range []string{"http-ready", "http-unready", "http-observer", "tcp-ready", "tcp-unready", "tcp-observer", "cancelled", "missing"} {
		t.Run(mode, func(t *testing.T) {
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/declared" {
					t.Error(r.URL)
				}
				if mode == "http-unready" {
					w.WriteHeader(503)
				}
			}))
			defer h.Close()
			b := &Backend{env: &checks.Env{BaseURL: h.URL}, readiness: &scenario.Scenario{App: scenario.App{Health: scenario.Health{Path: "/declared"}}}}
			if mode == "http-observer" {
				b.env.Stopped = func(context.Context) (string, bool, error) { return "", false, errors.New("observer") }
			}
			if mode[:3] == "tcp" {
				b.readiness.App.Health.TCP = true
				b.TCPProbe = func(context.Context) error {
					if mode == "tcp-unready" {
						return TCPUnavailable()
					}
					if mode == "tcp-observer" {
						return errors.New("daemon")
					}
					return nil
				}
			}
			if mode == "missing" {
				b.readiness = nil
			}
			c, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancelled" {
				cancel()
			}
			v, e := b.VerifyServiceReadiness(c)
			unknown := mode == "http-observer" || mode == "tcp-observer" || mode == "cancelled" || mode == "missing"
			if unknown {
				if e == nil || v.Verified {
					t.Fatal(v, e)
				}
				return
			}
			if e != nil || !v.Verified || v.ServicesChecked != 1 || v.Passed != (mode == "http-ready" || mode == "tcp-ready") {
				t.Fatal(v, e)
			}
		})
	}
}
