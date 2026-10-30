package dockerbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strings"
	"testing"
)

func TestResetConfigurationReadsActualBackendContainer(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if _, err := b.ReadResetConfiguration(context.Background()); err == nil {
		t.Fatal("pre-setup accepted")
	}
	if err := b.Setup(context.Background(), scn("busybox:1.36")); err != nil {
		t.Fatal(err)
	}
	current := "one"
	b.Exec = func(_ context.Context, args ...string) (string, error) {
		if len(args) != 5 || args[3] != dockercli.ResetConfigFormat || args[4] != b.name {
			t.Fatal("not actual backend inspect", args)
		}
		return fmt.Sprintf(`{"image":%q,"labels":{"korix.run":%q,"korix.managed":"true","korix.role":"app"},"env":["VALUE=%s"],"entrypoint":null,"cmd":["run"],"user":"","workdir":""}`, b.base.Image, b.RunID, current), nil
	}
	first, err := b.ReadResetConfiguration(context.Background())
	if err != nil || len(first) != 1 || len(first["app"]) != 64 {
		t.Fatal(first, err)
	}
	current = "two"
	second, err := b.ReadResetConfiguration(context.Background())
	if err != nil || second["app"] == first["app"] || strings.Contains(second["app"], "two") {
		t.Fatal("actual private config drift lost", err)
	}
}
