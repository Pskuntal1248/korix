package admission

import (
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"path/filepath"
	"testing"
)

func TestGraphSourceFixedServiceAdmission(t *testing.T) {
	root, _ := filepath.Abs("../..")
	for _, mode := range []string{"ok", "no-service", "wrong-service", "no-grant", "wrong-target", "metadata", "wrong-version"} {
		t.Run(mode, func(t *testing.T) {
			s, e := scenario.Load(filepath.Join(root, "test/multiservice/cpu-quota-scenario.yaml"))
			if e != nil {
				t.Fatal(e)
			}
			// Project-relative existing bounded fixture used only for effect-free admission.
			s.Mode = scenario.ModeIncidentLibrary
			s.Faults = nil
			s.App.Source = &sourcerepair.Config{Service: "db", Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}
			s.Agent.Tools = []string{"http_get", "read_source", "write_source", "rebuild_app", "llm", "submit"}
			s.Incident = &scenario.Incident{ID: "source-behavior-regression", Version: "2", Target: "db", Key: "app.py", Value: "test/multiservice/tcp-db/app.py", ExpectedCheck: "up"}
			switch mode {
			case "no-service":
				s.App.Source.Service = ""
			case "wrong-service":
				s.App.Source.Service = "unknown"
			case "no-grant":
				s.Agent.AllowedServices = nil
			case "wrong-target":
				s.Incident.Target = "api"
			case "metadata":
				s.App.Source.Editable = []string{"Dockerfile"}
			case "wrong-version":
				s.Incident.Version = "1"
			}
			p, e := Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
			if (e == nil) != (mode == "ok") {
				t.Fatal(mode, e)
			}
			if mode == "ok" && (p.Source == nil || p.Source.Config.Service != "db" || len(p.SourceFaultSHA256) != 64) {
				t.Fatal(p)
			}
		})
	}
}
