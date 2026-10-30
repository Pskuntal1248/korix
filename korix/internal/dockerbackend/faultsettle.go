package dockerbackend

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

// WaitFaultSettled waits out a config recreation's transport gap, not recovery.
// Any complete HTTP response (including failed readiness) or confirmed stopped
// state is settled. No response within the bounded window is still a possible
// intended fault; the runner independently demands its expected symptom.
// Parent cancellation and unreadable Docker state remain environment failures.
func (b *Backend) WaitFaultSettled(parent context.Context, s *scenario.Scenario) error {
	if s.App.Health.TCP {
		e := b.waitTCP(parent, s)
		if parent.Err() != nil {
			return parent.Err()
		}
		if errors.Is(e, errTCPUnavailable) {
			return nil
		}
		return e
	}
	within := s.App.Health.Within.Duration
	if within <= 0 {
		within = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, within)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		if parent.Err() != nil {
			return parent.Err()
		}
		if ctx.Err() != nil {
			return nil
		}
		env := b.CheckEnv()
		if env == nil {
			return errors.New("fault observation environment missing")
		}
		if env.Stopped != nil {
			_, stopped, e := env.Stopped(ctx)
			if e != nil {
				if parent.Err() != nil {
					return parent.Err()
				}
				if ctx.Err() != nil {
					return nil
				}
				return errors.New("fault running state unconfirmed")
			}
			if stopped {
				return nil
			}
		}
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, env.BaseURL+s.App.Health.Path, nil)
		if e != nil {
			return errors.New("fault observation request invalid")
		}
		resp, e := client.Do(req)
		if e == nil {
			resp.Body.Close()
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
			return nil
		case <-time.After(b.poll()):
		}
	}
}
