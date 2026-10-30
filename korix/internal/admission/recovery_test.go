package admission

import (
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteRecoveryRequiresExplicitContractAndOneLoss(t *testing.T) {
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/recovery-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"ok", "no-recovery", "write-grant-missing", "unknown-table", "wrong-target", "shared-archive", "no-preservation"} {
		t.Run(mode, func(t *testing.T) {
			s, e := scenario.Parse(strings.NewReader(string(raw)))
			if e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "no-recovery":
				s.App.Data.Recovery = nil
			case "write-grant-missing":
				s.Agent.AllowedServices = nil
			case "unknown-table":
				s.App.Data.Recovery.Table = "unknown"
			case "wrong-target":
				s.Incident.Target = "api"
			case "shared-archive":
				s.App.Data.Recovery.Volume = s.App.Data.Seed.Volume
			case "no-preservation":
				s.Preserve = nil
			}
			p, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
			if (e == nil) != (mode == "ok") {
				t.Fatal(mode, p, e)
			}
			if mode == "ok" && p.Recovery == nil {
				t.Fatal("missing admitted recovery")
			}
		})
	}
}
