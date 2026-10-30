package dockerbackend

import (
	"context"
	"errors"
	"net"
	"net/url"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

var errTCPUnavailable = errors.New("TCP dependency did not accept connection within readiness window")

// Only controller-selected loopback relay/published address is dialed. This is
// transport readiness, never protocol authentication, query or business health.
func (b *Backend) waitTCP(parent context.Context, s *scenario.Scenario) error {
	within := s.App.Health.Within.Duration
	if within <= 0 {
		within = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, within)
	defer cancel()
	for {
		if parent.Err() != nil {
			return parent.Err()
		}
		if ctx.Err() != nil {
			return errTCPUnavailable
		}
		env := b.CheckEnv()
		if env == nil {
			return errors.New("TCP check environment missing")
		}
		if env.Stopped != nil {
			_, stopped, e := env.Stopped(ctx)
			if e != nil {
				return errors.New("TCP running state unknown")
			}
			if stopped {
				return errTCPUnavailable
			}
		}
		if b.TCPProbe != nil {
			e := b.TCPProbe(ctx)
			if e == nil && parent.Err() != nil {
				return parent.Err()
			}
			if e == nil {
				return nil
			}
			if !errors.Is(e, errTCPUnavailable) {
				return e
			}
			select {
			case <-ctx.Done():
				if parent.Err() != nil {
					return parent.Err()
				}
				return errTCPUnavailable
			case <-time.After(b.poll()):
				continue
			}
		}
		u, e := url.Parse(env.BaseURL)
		if e != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || u.Port() == "" {
			return errors.New("TCP target must be controller loopback endpoint")
		}
		conn, e := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", u.Host)
		if e == nil {
			conn.Close()
			if parent.Err() != nil {
				return parent.Err()
			}
			return nil
		}
		select {
		case <-ctx.Done():
			if parent.Err() != nil {
				return parent.Err()
			}
			return errTCPUnavailable
		case <-time.After(b.poll()):
		}
	}
}

// TCPUnavailable marks a completed fixed probe's refused/timed-out connection,
// distinct from Docker exec/observer infrastructure failure.
func TCPUnavailable() error { return errTCPUnavailable }
