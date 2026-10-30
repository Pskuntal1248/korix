package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net"
	"net/url"
	"time"
)

func (b *Backend) VerifyServiceReadiness(c context.Context) (runner.ServiceReadiness, error) {
	r := runner.ServiceReadiness{}
	if b.readiness == nil || b.CheckEnv() == nil {
		return r, errors.New("readiness definition unavailable")
	}
	if c.Err() != nil {
		return r, c.Err()
	}
	h := b.readiness.App.Health
	passed := false
	if h.TCP {
		var e error
		if b.TCPProbe != nil {
			e = b.TCPProbe(c)
		} else {
			u, err := url.Parse(b.CheckEnv().BaseURL)
			if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || u.Port() == "" {
				return r, errors.New("invalid readiness endpoint")
			}
			conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(c, "tcp", u.Host)
			if err == nil {
				conn.Close()
			} else {
				e = errTCPUnavailable
			}
		}
		if e != nil && !errors.Is(e, errTCPUnavailable) {
			return r, errors.New("readiness observer unavailable")
		}
		passed = e == nil
	} else {
		v := checks.Once(c, b.CheckEnv(), scenario.Check{ID: "readiness", Type: scenario.CheckHTTP, Path: h.Path, Status: h.Status})
		if v.Reason == checks.ReasonInfra {
			return r, errors.New("readiness observer unavailable")
		}
		passed = v.Passed
	}
	if c.Err() != nil {
		return r, c.Err()
	}
	r.Verified = true
	r.Passed = passed
	r.ServicesChecked = 1
	if !passed {
		r.Unready = []string{"app"}
	}
	return r, nil
}
