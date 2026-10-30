package graphbackend

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"strings"
	"testing"
)

func TestLogicalConfigResetOwnedReadonlyHelperAndFailures(t *testing.T) {
	for _, bad := range []string{"", "ownership", "image", "reply", "cleanup", "declaration", "unpinned"} {
		t.Run(bad, func(t *testing.T) {
			values := map[string]string{"MODE": "ok"}
			raw, _ := json.Marshal(values)
			digest := fmt.Sprintf("%x", sha256.Sum256(raw))
			image := "sha256:" + strings.Repeat("a", 64)
			b := &Backend{RunID: "reset-test-1234", primary: &dockerbackend.Backend{}, helperImageID: image, configPlan: &configfile.Plan{Config: configfile.Config{Service: "api", Volume: "settings", File: "/config/app.json", Values: values}, Mount: "/config", SHA256: digest}}
			b.Exec = func(_ context.Context, args ...string) (string, error) {
				switch args[0] {
				case "volume":
					if bad == "ownership" {
						return "[]", nil
					}
					return `[{"Name":"korix-reset-test-1234-settings","Labels":{"korix.run":"reset-test-1234","korix.managed":"true"}}]`, nil
				case "image", "container":
					if bad == "image" {
						return "changed", nil
					}
					return image, nil
				case "run":
					line := strings.Join(args, " ")
					for _, want := range []string{"--network none", "--read-only", "volume-nocopy,readonly", image} {
						if !strings.Contains(line, want) {
							t.Fatal("unsafe config reset helper", line)
						}
					}
					if bad == "reply" {
						return `{"verified":true,"passed":false}`, nil
					}
					return `{"verified":true,"passed":true}`, nil
				case "rm":
					if bad == "cleanup" {
						return "", errors.New("unconfirmed")
					}
				}
				return "", nil
			}
			if bad == "declaration" {
				b.configPlan.Config.Values["MODE"] = "changed"
			}
			if bad == "unpinned" {
				b.helperImageID = ""
			}
			got, e := b.ReadResetLogicalConfig(context.Background())
			if bad == "" {
				if e != nil || got["api"] != digest {
					t.Fatal(got, e)
				}
			} else if e == nil {
				t.Fatal("unverifiable reset accepted")
			}
		})
	}
}
