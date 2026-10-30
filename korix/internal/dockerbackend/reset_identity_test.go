package dockerbackend

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestResetImageReadbackUsesCurrentContainer(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if _, err := b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("before setup accepted")
	}
	if err := b.Setup(context.Background(), scn("busybox:1.36")); err != nil {
		t.Fatal(err)
	}
	got, err := b.ReadResetImages(context.Background())
	if err != nil || got["app"] != b.base.Image || len(got) != 1 {
		t.Fatal(got, err)
	}
	b.Exec = func(context.Context, ...string) (string, error) { return "sha256:" + strings.Repeat("b", 64), nil }
	if _, err = b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("drift accepted")
	}
	b.Exec = func(context.Context, ...string) (string, error) { return "", errors.New("daemon unavailable") }
	if _, err = b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("missing readback accepted")
	}
}

func TestResetAgentImageReadbackAndCancellation(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if err := b.Setup(context.Background(), scn("busybox:1.36")); err != nil {
		t.Fatal(err)
	}
	b.agentImage = b.base.Image
	got, err := b.ReadResetImages(context.Background())
	if err != nil || got["agent"] != b.agentImage {
		t.Fatal(got, err)
	}
	original := b.Exec
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if args[0] == "image" {
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		return original(c, args...)
	}
	if _, err = b.ReadResetImages(context.Background()); err == nil {
		t.Fatal("agent image mismatch accepted")
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = b.ReadResetImages(c); err == nil {
		t.Fatal("cancelled read accepted")
	}
}

func TestInitialAppLaunchUsesResolvedImageNotMutableTag(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if err := b.Setup(context.Background(), scn("mutable:latest")); err != nil {
		t.Fatal(err)
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "run ") && (strings.Contains(call, "mutable:latest") || !strings.Contains(call, "sha256:"+strings.Repeat("a", 64))) {
			t.Fatal("tag reached launch", call)
		}
	}
}
func TestPinnedBaselineMismatchRefusesBeforeNetworkAndLaunch(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	b.ExpectedAppImage = "sha256:" + strings.Repeat("b", 64)
	if err := b.Setup(context.Background(), scn("mutable:latest")); err == nil {
		t.Fatal("wrong baseline accepted")
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "network ") || strings.HasPrefix(call, "run ") {
			t.Fatal("effects before baseline identity", call)
		}
	}
}
func TestActualAppImageMustMatchResolvedImage(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	original := b.Exec
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if args[0] == "image" {
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		return original(c, args...)
	}
	if err := b.Setup(context.Background(), scn("mutable:latest")); err == nil {
		t.Fatal("actual image drift accepted")
	}
}

func TestMissingAppImageIsPreparedThenImmutableLaunch(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	original := b.Exec
	pulled := false
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if args[0] == "image" && args[1] == "inspect" && !pulled {
			return "", errors.New("not local")
		}
		if args[0] == "image" && args[1] == "ls" {
			return "", nil
		}
		if args[0] == "pull" {
			pulled = true
			return "", nil
		}
		return original(c, args...)
	}
	if err := b.Setup(context.Background(), scn("missing:latest")); err != nil || !pulled {
		t.Fatal(err, pulled)
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "run ") && strings.Contains(call, "missing:latest") {
			t.Fatal("mutable image launch", call)
		}
	}
}
