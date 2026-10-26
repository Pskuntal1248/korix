package gateway

import (
	"testing"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

// The scenario validator and the gateway each keep a tool list. They drifted
// once (get_env and set_env were served by the gateway but rejected by the
// validator), so this pins them: every tool the gateway knows must be accepted
// by the validator, except the ones deliberately not offered yet.
func TestValidatorAcceptsEveryToolTheGatewayServes(t *testing.T) {
	notOffered := map[string]bool{ToolRestartApp: true}
	for name := range known {
		if notOffered[name] {
			if scenario.ValidTool(name) {
				t.Errorf("%s is design-only and must not be accepted yet", name)
			}
			continue
		}
		if !scenario.ValidTool(name) {
			t.Errorf("gateway serves %q but the scenario validator rejects it", name)
		}
	}
}
