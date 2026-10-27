package dockerbackend

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestServiceLogsOwnedBoundedAndFiltered(t *testing.T) {
	b := &Backend{}
	if _, e := b.ServiceLogs(context.Background()); e == nil {
		t.Fatal("before setup")
	}
	b.name = "korix-app-run-12345678-db"
	b.ServiceLogReader = func(_ context.Context, name string) (string, bool, error) {
		if name != b.name {
			t.Fatal(name)
		}
		return strings.Repeat("x", 9000) + " password=shortpass Bearer abcdefghijkl https://u:shortpass@e.invalid", false, nil
	}
	out, e := b.ServiceLogs(context.Background())
	if e != nil || !strings.Contains(out, `"truncated":true`) || strings.Contains(out, "shortpass") || strings.Contains(out, "abcdefghijkl") || len(out) > 9000 {
		t.Fatal(out, e)
	}
	b.ServiceLogReader = func(context.Context, string) (string, bool, error) {
		return "private-error", false, errors.New("private-error")
	}
	if out, e = b.ServiceLogs(context.Background()); e == nil || strings.Contains(out, "private-error") || strings.Contains(e.Error(), "private-error") {
		t.Fatal(out, e)
	}
}
