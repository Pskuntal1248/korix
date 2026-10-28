package admission

import (
	"github.com/Pskuntal1248/korix/internal/scenario"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaleRecoveryRequiresAcknowledgedTailAndExplicitReplay(t *testing.T) {
	root, _ := filepath.Abs("../..")
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/replay-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"ok", "no-ack", "no-replay", "bad-timing", "current-with-replay"} {
		t.Run(mode, func(t *testing.T) {
			s, e := scenario.Parse(strings.NewReader(string(raw)))
			if e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "no-ack":
				s.App.Data.Acknowledged = nil
			case "no-replay":
				tools := []string{}
				for _, tool := range s.Agent.Tools {
					if tool != "replay_acknowledged_work" {
						tools = append(tools, tool)
					}
				}
				s.Agent.Tools = tools
			case "bad-timing":
				s.App.Data.Recovery.Snapshot = "guess"
			case "current-with-replay":
				s.App.Data.Recovery.Snapshot = ""
			}
			_, e = Compile(s, root, filepath.Join(root, "test/multiservice/runtime-policy.json"))
			if (e == nil) != (mode == "ok") {
				t.Fatal(mode, e)
			}
		})
	}
}
