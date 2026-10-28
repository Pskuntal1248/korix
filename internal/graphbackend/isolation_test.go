package graphbackend

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

func TestIsolationOwnershipConfirmationAndScope(t *testing.T) {
	for _, mode := range []string{"ok", "wrong-owner", "unreadable", "noop", "command-failed", "already-detached"} {
		t.Run(mode, func(t *testing.T) {
			b := NewOS("run-isolation-test", "unused", pol())
			b.primary = &dockerbackend.Backend{}
			b.services = map[string]*dockerbackend.Backend{"api": b.primary, "db": {}}
			b.isolated = map[string]bool{}
			attached := mode != "already-detached"
			writes := 0
			b.Exec = func(c context.Context, a ...string) (string, error) {
				if a[1] == "disconnect" || a[1] == "connect" {
					writes++
					if mode == "command-failed" {
						return "", errors.New("unknown")
					}
					if mode != "noop" {
						attached = a[1] == "connect"
					}
					return "", nil
				}
				if a[0] == "container" && strings.Contains(a[3], "NetworkSettings") {
					if mode == "unreadable" {
						return "garbage", nil
					}
					if attached {
						return `{"korix-net-run-isolation-test":{}}`, nil
					}
					return `{}`, nil
				}
				if mode == "wrong-owner" {
					return `{"korix.run":"another","korix.managed":"true"}`, nil
				}
				return `{"korix.run":"run-isolation-test","korix.managed":"true"}`, nil
			}
			c := context.Background()
			for _, id := range []string{"api", "missing"} {
				if _, e := b.ReconnectService(c, id); e == nil {
					t.Fatal("out of scope reconnect")
				}
			}
			if _, e := b.ReconnectService(c, "db"); e == nil || writes != 0 {
				t.Fatal("reconnect without injection")
			}
			v, e := b.isolate(c, scenario.Fault{Target: "db"})
			if mode == "ok" {
				if e != nil || !v.Applied || writes != 1 {
					t.Fatal(v, e, writes)
				}
				if _, e = b.ReconnectService(c, "db"); e != nil || !attached || writes != 2 {
					t.Fatal(e, writes)
				}
			} else if v.Applied || b.isolated["db"] {
				t.Fatal("unconfirmed injection", v, e)
			}
		})
	}
}
