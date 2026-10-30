package admission

import (
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceRepairAdmissionRefusesUnsupportedBoundaries(t *testing.T) {
	for _, mode := range []string{"ok", "resilience", "metadata", "wrong-target", "unsafe-patch", "nul-patch", "no-source", "image-only"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			os.Mkdir(filepath.Join(root, "app"), 0700)
			os.WriteFile(filepath.Join(root, "app/Dockerfile"), []byte("FROM scratch\n"), 0600)
			os.WriteFile(filepath.Join(root, "app/app.py"), []byte("healthy"), 0600)
			os.WriteFile(filepath.Join(root, "broken.py"), []byte("broken"), 0600)
			s := parse(t, strings.Replace(basic, "mode: resilience", "mode: custom_fault", 1))
			os.Mkdir(filepath.Join(root, "agent"), 0700)
			os.WriteFile(filepath.Join(root, "agent/Dockerfile"), []byte("FROM scratch\n"), 0600)
			s.Agent = &scenario.Agent{Runtime: "command", Build: &scenario.AgentBuild{Context: "agent"}, Entrypoint: "python /agent.py", Tools: []string{"submit"}}
			s.App.Port = 0
			s.Limits.Agent = s.Limits.Setup
			s.App.Image = ""
			s.App.Build = &scenario.Build{Context: "app", Port: 8080}
			s.App.Source = &sourcerepair.Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}
			s.Faults = []scenario.Fault{{ID: "source", Type: scenario.FaultSourceOverlay, Target: "app", Params: map[string]string{"file": "app.py", "patch": "broken.py"}}}
			switch mode {
			case "resilience":
				s.Mode = scenario.ModeResilience
			case "metadata":
				s.App.Source.Editable = []string{"Dockerfile"}
			case "wrong-target":
				s.Faults[0].Target = "other"
			case "unsafe-patch":
				s.Faults[0].Params["patch"] = "../private.py"
			case "nul-patch":
				os.WriteFile(filepath.Join(root, "broken.py"), []byte{0}, 0600)
			case "no-source":
				s.App.Source = nil
			case "image-only":
				s.App.Build = nil
				s.App.Image = "app:test"
			}
			plan, e := Compile(s, root, "")
			if (e == nil) != (mode == "ok") {
				t.Fatal(mode, e)
			}
			if mode == "ok" {
				if len(plan.SourceFaultSHA256) != 64 {
					t.Fatal("replacement bytes unpinned")
				}
				os.WriteFile(filepath.Join(root, "broken.py"), []byte("different"), 0600)
				next, e := Compile(s, root, "")
				if e != nil || next.SourceFaultSHA256 == plan.SourceFaultSHA256 {
					t.Fatal("replacement drift not represented", e)
				}
			}
		})
	}
}
