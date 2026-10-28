package admission

import (
	"github.com/Pskuntal1248/korix/internal/scenario"
	"path/filepath"
	"testing"
)

func TestFaultWorkExplicitTimingAndRecoveryExclusion(t *testing.T) {
	root, _ := filepath.Abs("../..")
	for _, mode := range []string{"default", "fault-time", "unknown", "recovery"} {
		s, e := scenario.Load(filepath.Join(root, "test/multiservice/ack-work-scenario.yaml"))
		if e != nil {
			t.Fatal(e)
		}
		if mode != "default" {
			s.App.Data.Acknowledged.Timing = "after-fault"
		}
		if mode == "unknown" {
			s.App.Data.Acknowledged.Timing = "during-agent"
		}
		if mode == "recovery" {
			other, _ := scenario.Load(filepath.Join(root, "test/multiservice/replay-scenario.yaml"))
			s.App.Data.Recovery = other.App.Data.Recovery
		}
		_, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
		if (e == nil) != (mode == "default" || mode == "fault-time") {
			t.Fatal(mode, e)
		}
	}
}
