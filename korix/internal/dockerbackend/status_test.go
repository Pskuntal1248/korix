package dockerbackend

import (
	"context"
	"strings"
	"testing"
)

func TestSingleStatusProjectionExcludesPrivateConfig(t *testing.T) {
	b := &Backend{}
	if _, err := b.ServiceStatus(context.Background()); err == nil {
		t.Fatal("status before setup")
	}
	b.name = "korix-app-owned"
	b.Exec = func(context.Context, ...string) (string, error) {
		return `[{"State":{"Running":true,"Status":"running","ExitCode":0},"Config":{"Env":["SECRET=private"]},"Id":"private-container-id"}]`, nil
	}
	out, err := b.ServiceStatus(context.Background())
	if err != nil || strings.Contains(out, "private") || !strings.Contains(out, `"running":true`) {
		t.Fatal(out, err)
	}
}
