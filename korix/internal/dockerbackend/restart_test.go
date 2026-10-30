package dockerbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/checks"
	"strings"
	"testing"
)

func TestRestartAppUsesCurrentContainerAndRefreshesCheckAddress(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprint(running), func(t *testing.T) {
			b := &Backend{name: "korix-app-run-12345678"}
			b.setEnv(&checks.Env{BaseURL: "http://old"})
			calls := []string{}
			stateCalls := 0
			b.Exec = func(_ context.Context, a ...string) (string, error) {
				calls = append(calls, strings.Join(a, " "))
				if a[0] == "inspect" {
					stateCalls++
					return fmt.Sprintf(`[{"State":{"Running":%v}}]`, running || stateCalls > 1), nil
				}
				return "", nil
			}
			b.PortResolver = func(context.Context) (string, error) { return "127.0.0.1:12345", nil }
			if note, e := b.RestartApp(context.Background()); e != nil || !strings.Contains(note, "configuration") {
				t.Fatal(note, e)
			}
			want := "start "
			if running {
				want = "restart "
			}
			if !strings.Contains(strings.Join(calls, "\n"), want+b.name) || strings.Contains(strings.Join(calls, "\n"), "rm ") {
				t.Fatal(calls)
			}
			if b.CheckEnv().BaseURL != "http://127.0.0.1:12345" {
				t.Fatal(b.CheckEnv())
			}
		})
	}
}
