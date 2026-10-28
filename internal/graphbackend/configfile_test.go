package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"strings"
	"testing"
)

func TestJSONConfigReadHelperLeastPrivilegeOwnershipAndFailures(t *testing.T) {
	for _, mode := range []string{"read", "set", "ownership", "identity", "cleanup"} {
		t.Run(mode, func(t *testing.T) {
			b := NewOS("run-12345678", "unused", pol())
			b.configPlan = &configfile.Plan{Config: configfile.Config{Service: "db", Volume: "config", File: "/config/app.json", Values: map[string]string{"MODE": "ok"}}, Mount: "/config"}
			helper := false
			b.Exec = func(c context.Context, a ...string) (string, error) {
				switch a[0] {
				case "volume":
					if mode == "ownership" {
						return `[]`, nil
					}
					return `[{"Name":"korix-run-12345678-config","Labels":{"korix.run":"run-12345678","korix.managed":"true"}}]`, nil
				case "run":
					helper = true
					line := strings.Join(a, " ")
					if !strings.Contains(line, "--network none") || !strings.Contains(line, "--read-only") || !strings.Contains(line, "--cap-drop ALL") || !strings.Contains(line, "--security-opt no-new-privileges") {
						t.Fatal(line)
					}
					readonly := strings.Contains(line, "dst=/config,volume-nocopy,readonly")
					if readonly != (mode != "set") {
						t.Fatal("wrong mount permission", line)
					}
					return `{"values":{"MODE":"ok"}}`, nil
				case "container":
					if mode == "identity" {
						return "bad", nil
					}
					return "sha256:" + strings.Repeat("a", 64), nil
				case "rm":
					if mode == "cleanup" {
						return "", fmt.Errorf("unavailable")
					}
				}
				return "", nil
			}
			op := "read"
			if mode == "set" {
				op = "set"
			}
			_, e := b.configOperation(context.Background(), op, "MODE", "ok")
			if mode == "read" || mode == "set" {
				if e != nil {
					t.Fatal(e)
				}
			} else if e == nil {
				t.Fatal("unknown helper accepted")
			}
			if mode == "ownership" && helper {
				t.Fatal("effect before ownership")
			}
		})
	}
}
