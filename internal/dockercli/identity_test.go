package dockercli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestExactImageIdentity(t *testing.T) {
	for _, bad := range []string{"", "app:latest", "sha256:abc", strings.Repeat("a", 64), "sha256:" + strings.Repeat("A", 64), "sha256:" + strings.Repeat("a", 64) + "\nprivate"} {
		if _, e := ContainerImage(context.Background(), func(context.Context, ...string) (string, error) { return bad, nil }, "owned"); e == nil {
			t.Fatal(bad)
		}
	}
	good := "sha256:" + strings.Repeat("a", 64)
	for _, fn := range []func(context.Context, Exec, string) (string, error){ContainerImage, ImageID} {
		id, e := fn(context.Background(), func(_ context.Context, a ...string) (string, error) {
			if len(a) != 5 || a[2] != "--format" || a[4] != "owned" {
				t.Fatal(a)
			}
			return good + "\n", nil
		}, "owned")
		if e != nil || id != good {
			t.Fatal(id, e)
		}
	}
	if _, e := ContainerImage(context.Background(), func(context.Context, ...string) (string, error) { return good, errors.New("failure") }, "owned"); e == nil {
		t.Fatal("failed inspect accepted")
	}
}

func TestAwaitContainerImageCreationBoundary(t *testing.T) {
	good := "sha256:" + strings.Repeat("a", 64)
	calls := 0
	id, e := AwaitContainerImage(context.Background(), func(context.Context, ...string) (string, error) {
		calls++
		if calls < 3 {
			return "", &ExitError{Code: 1, Stderr: "Error response from daemon: No such container: owned"}
		}
		return good, nil
	}, "owned")
	if e != nil || id != good || calls != 3 {
		t.Fatal(id, e, calls)
	}
	for _, err := range []error{errors.New("connection lost"), &ExitError{Code: 1, Stderr: "permission denied"}, &ExitError{Code: 125, Stderr: "No such container: owned"}} {
		calls = 0
		_, e = AwaitContainerImage(context.Background(), func(context.Context, ...string) (string, error) { calls++; return "", err }, "owned")
		if e == nil || calls != 1 {
			t.Fatal("unexpected retry", e, calls)
		}
	}
	c, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, e = AwaitContainerImage(c, func(context.Context, ...string) (string, error) {
		return "", &ExitError{Code: 1, Stderr: "No such container: owned"}
	}, "owned")
	if e == nil {
		t.Fatal("missing container admitted")
	}
}

func TestAwaitContainerImageDoesNotNormalizeRealIdentities(t *testing.T) {
	// Index/config interpretation belongs to an independently verified mapping,
	// never a hash-prefix/string normalization at the launch boundary.
	observed := "sha256:" + strings.Repeat("b", 64)
	calls := 0
	actual, err := AwaitContainerImage(context.Background(), func(context.Context, ...string) (string, error) { calls++; return observed, nil }, "owned")
	if err != nil || actual != observed || calls != 1 {
		t.Fatal(actual, err, calls)
	}
	for _, bad := range []string{"sha256:abc", observed + "\nprivate", "app:latest", ""} {
		calls = 0
		_, err = AwaitContainerImage(context.Background(), func(context.Context, ...string) (string, error) { calls++; return bad, nil }, "owned")
		if err == nil || calls != 1 {
			t.Fatal("invalid identity normalized/retried", bad, err, calls)
		}
	}
}
