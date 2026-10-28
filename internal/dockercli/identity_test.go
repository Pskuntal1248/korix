package dockercli

import (
	"context"
	"errors"
	"strings"
	"testing"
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
