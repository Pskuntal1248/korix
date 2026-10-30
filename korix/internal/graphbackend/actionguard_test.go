package graphbackend

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"

	"github.com/Pskuntal1248/korix/internal/failure"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"strings"
	"testing"
)

func TestActionRuntimeLatchSurvivesLaterRestoration(t *testing.T) {
	for _, mode := range []string{"same", "changed", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			be := dockerbackend.NewOS("run-guard-test", t.TempDir())
			phase := "same"
			be.Exec = func(_ context.Context, a ...string) (string, error) {
				switch a[0] {
				case "image":
					return "sha256:" + strings.Repeat("b", 64), nil
				case "port":
					return "127.0.0.1:54321", nil
				case "container":
					if a[3] == "{{.Image}}" {
						return "sha256:" + strings.Repeat("b", 64), nil
					}
					if strings.Contains(a[3], "HostConfig.Memory") {
						if phase == "unavailable" {
							return "invalid", nil
						}
						if phase == "changed" {
							return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":536870912,"nano_cpus":1000000000,"pids":128,"readonly":true,"privileged":false,"network_mode":"none","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
						}
						return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":1000000000,"pids":128,"readonly":true,"privileged":false,"network_mode":"none","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
					}
				}
				return "", nil
			}
			s := &scenario.Scenario{App: scenario.App{Image: "test:synthetic", Port: 8080, Health: scenario.Health{Path: "/"}}}
			if e := be.Setup(ctx, s); e != nil {
				t.Fatal(e)
			}
			b := &Backend{Prepared: &application.ComposePlan{Application: application.Prepared{Services: []application.Service{{ID: "api"}}}}, order: []string{"api"}, services: map[string]*dockerbackend.Backend{"api": be}}
			if e := b.CheckActionConstraints(ctx); e != nil {
				t.Fatal(e)
			}
			phase = mode
			e := b.CheckActionConstraints(ctx)
			if mode == "same" {
				if e != nil {
					t.Fatal(e)
				}
				return
			}
			if e == nil || b.ActionConstraintError() == nil {
				t.Fatal("not latched", e)
			}
			if mode == "changed" && failure.ClassOf(e) != failure.Agent {
				t.Fatal(e)
			}
			if mode == "unavailable" && failure.ClassOf(e) != failure.Environment {
				t.Fatal(e)
			}
			phase = "same"
			if e = b.CheckActionConstraints(ctx); e == nil {
				t.Fatal("later restoration erased violation")
			}

		})
	}
}
