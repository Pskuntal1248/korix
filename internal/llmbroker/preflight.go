package llmbroker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// CompletePreflight is a fixed capability probe, never dynamic tool-schema input.
// Both modes use ordinary broker reserve/settle and the same aggregate ledger.
func (b *Broker) CompletePreflight(ctx context.Context, mode string) (string, error) {
	var out Message
	var e error
	switch mode {
	case "text":
		out, e = b.complete(ctx, []Message{{Role: "system", Content: "Reply with exactly ok."}, {Role: "user", Content: "say ok"}}, false)
	case "tool":
		out, e = b.completeWithPreflight(ctx, []Message{{Role: "system", Content: "This is a preflight check. You must call the provided tool; do not answer with normal text."}, {Role: "user", Content: `Call preflight_echo with value "ok".`}}, true, true)
	default:
		return "", errors.New("fixed capability probe mode required")
	}
	if e != nil {
		return "", e
	}
	raw, e := json.Marshal(out)
	return string(raw), e
}
func validatePreflightReply(m Message, finish string) error {
	fail := func() error { return errors.New("fixed preflight echo with exact argument required") }
	if m.Refusal != "" || finish != "tool_calls" || len(m.ToolCalls) != 1 {
		return fail()
	}
	c := m.ToolCalls[0]
	if c.Type != "function" || len(c.ID) < 1 || len(c.ID) > 128 || c.Function.Name != "preflight_echo" || strictJSON(c.Function.Arguments) != nil {
		return fail()
	}
	var a map[string]string
	if json.Unmarshal([]byte(c.Function.Arguments), &a) != nil || len(a) != 1 || strings.ToLower(a["value"]) != "ok" {
		return fail()
	}
	return nil
}
