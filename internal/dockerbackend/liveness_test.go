package dockerbackend

import (
	"context"
	"errors"
	"testing"
)

func TestSelectedLivenessObservation(t *testing.T) {
	for _, mode := range []string{"running", "stopped", "null", "missing", "extra", "duplicate", "malformed", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			b := &Backend{name: "selected"}
			b.Exec = func(_ context.Context, a ...string) (string, error) {
				if len(a) != 5 || a[3] != RunningStateFormat || a[4] != "selected" {
					t.Fatal(a)
				}
				switch mode {
				case "running":
					return `{"running":true}`, nil
				case "stopped":
					return `{"running":false}`, nil
				case "null":
					return `{"running":null}`, nil
				case "missing":
					return `{}`, nil
				case "duplicate":
					return `{"running":false,"running":true}`, nil
				case "extra":
					return `{"running":true,"env":"not-collected"}`, nil
				case "unavailable":
					return "", errors.New("daemon")
				}
				return "broken", nil
			}
			v, e := b.VerifyServiceLiveness(context.Background())
			if mode == "running" || mode == "stopped" {
				if e != nil || !v.Verified || v.ServicesChecked != 1 || v.Passed != (mode == "running") {
					t.Fatal(v, e)
				}
			} else if e == nil || v.Verified {
				t.Fatal(v, e)
			}
		})
	}
}
