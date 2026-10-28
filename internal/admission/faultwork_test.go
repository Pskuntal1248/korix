package admission

import (
	"github.com/Pskuntal1248/korix/internal/scenario"
	"path/filepath"
	"testing"
)

func TestFaultWorkExplicitTimingAndRecoveryExclusion(t *testing.T) {
	root, _ := filepath.Abs("../..")
	for _, mode := range []string{"default", "fault-time", "during-repair", "during-recovery", "unknown", "recovery", "bad-cadence"} {
		s, e := scenario.Load(filepath.Join(root, "test/multiservice/ack-work-scenario.yaml"))
		if e != nil {
			t.Fatal(e)
		}
		if mode != "default" {
			s.App.Data.Acknowledged.Timing = "after-fault"
		}
		if mode == "during-repair" || mode == "during-recovery" || mode == "bad-cadence" {
			s.App.Data.Acknowledged.Timing = "during-repair"
		}
		if mode == "bad-cadence" {
			s.App.Data.Acknowledged.IntervalMS = 1
		}
		if mode == "unknown" {
			s.App.Data.Acknowledged.Timing = "during-agent"
		}
		if mode == "recovery" || mode == "during-recovery" {
			other, _ := scenario.Load(filepath.Join(root, "test/multiservice/replay-scenario.yaml"))
			s.App.Data.Recovery = other.App.Data.Recovery
		}
		_, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
		if (e == nil) != (mode == "default" || mode == "fault-time" || mode == "during-repair") {
			t.Fatal(mode, e)
		}
	}
}
