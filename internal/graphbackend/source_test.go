package graphbackend

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"testing"
)

func TestSourceSetupRejectsMismatchedFixedContractBeforeDocker(t *testing.T) {
	for _, mode := range []string{"missing", "target", "editable", "undeclared"} {
		t.Run(mode, func(t *testing.T) {
			root, s := fixture(t, model)
			cfg := sourcerepair.Config{Service: "db", Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}
			s.App.Source = &cfg
			b := NewOS("run-12345678", root, pol())
			calls := 0
			b.Exec = func(context.Context, ...string) (string, error) { calls++; return "", nil }
			if mode != "missing" {
				p := sourcerepair.Plan{Config: cfg, SHA256: "pinned"}
				p.Config.Inputs = append([]string(nil), cfg.Inputs...)
				p.Config.Editable = append([]string(nil), cfg.Editable...)
				if mode == "target" {
					p.Config.Service = "api"
				}
				if mode == "editable" {
					p.Config.Editable = []string{"other.py"}
				}
				if e := b.ConfigureSource(p, "candidate", func(sourcerepair.Event) error { return nil }); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "undeclared" {
				s.App.Source = nil
			}
			if e := b.Setup(context.Background(), s); e == nil || calls != 0 {
				t.Fatal("mismatch reached Docker", e, calls)
			}
		})
	}
}
