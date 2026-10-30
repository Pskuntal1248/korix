package dockercli

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPrepareMissingImagePullsOnceThenPins(t *testing.T) {
	hash := "sha256:" + strings.Repeat("a", 64)
	pulled := false
	calls := []string{}
	got, err := PrepareImage(context.Background(), func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "pull" {
			if pulled {
				t.Fatal("duplicate pull")
			}
			pulled = true
			return "", nil
		}
		if args[1] == "ls" {
			return "", nil
		}
		if !pulled {
			return "", errors.New("not local")
		}
		return hash, nil
	}, "python:3.12-alpine", true)
	if err != nil || got != hash || !pulled || len(calls) != 4 {
		t.Fatal(got, err, calls)
	}
}
func TestPrepareImageNeverPullsOnUncertaintyOrPinnedFailure(t *testing.T) {
	for _, mode := range []string{"daemon", "existing", "built", "pinned", "cancelled"} {
		pulls := 0
		c := context.Background()
		if mode == "cancelled" {
			var cancel context.CancelFunc
			c, cancel = context.WithCancel(c)
			cancel()
		}
		ref := "app:latest"
		if mode == "pinned" {
			ref = "sha256:" + strings.Repeat("a", 64)
		}
		_, err := PrepareImage(c, func(_ context.Context, args ...string) (string, error) {
			if args[0] == "pull" {
				pulls++
				return "", nil
			}
			if len(args) > 1 && args[1] == "ls" && mode == "existing" {
				return "sha256:" + strings.Repeat("a", 64), nil
			}
			return "", errors.New("unavailable")
		}, ref, mode != "built")
		if err == nil || pulls != 0 {
			t.Fatal(mode, err, pulls)
		}
	}
}

func TestPrepareImagePullFailureAndUnverifiableResultRefuse(t *testing.T) {
	for _, failure := range []string{"pull", "identity"} {
		pulls := 0
		_, err := PrepareImage(context.Background(), func(_ context.Context, args ...string) (string, error) {
			if args[0] == "pull" {
				pulls++
				if failure == "pull" {
					return "", errors.New("network")
				}
				return "", nil
			}
			if args[1] == "ls" {
				return "", nil
			}
			return "", errors.New("missing identity")
		}, "registry.example/app:v1", true)
		if err == nil || pulls != 1 {
			t.Fatal(failure, err, pulls)
		}
	}
}
