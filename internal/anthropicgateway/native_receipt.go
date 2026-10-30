package anthropicgateway

import (
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"math"
	"regexp"
)

// NativeReceipt parses only the documented non-streaming MessagesResult
// extension, not client list-price estimates, SSE deltas or generation lookups.
// https://openrouter.ai/openapi.json defines usage.cost and provider as optional;
// absence/null is unknown billing, never zero. This parser is not wired to a
// live transport and does not establish that a particular account returns them.
// Native msg_* identities must not be fabricated into gen-* lookup identities.
type NativeReceipt struct {
	MessageID, Model, Provider string
	USD                        float64
	Tokens                     int
}

func ParseNativeReceipt(raw []byte, model, provider string) (NativeReceipt, error) {
	fail := func() (NativeReceipt, error) {
		return NativeReceipt{}, errors.New("native Messages billed receipt missing, mismatched or unsupported")
	}
	if len(raw) == 0 || len(raw) > 1<<20 {
		return fail()
	}
	parsed, e := jsonoracle.Decode(string(raw))
	object, ok := parsed.(map[string]any)
	if e != nil || !ok {
		return fail()
	}
	id, ok := object["id"].(string)
	if !ok || !regexp.MustCompile(`^msg_[A-Za-z0-9_-]{1,124}$`).MatchString(id) || object["type"] != "message" || object["role"] != "assistant" || object["model"] != model || object["provider"] != provider || provider != "Anthropic" {
		return fail()
	}
	usage, ok := object["usage"].(map[string]any)
	if !ok {
		return fail()
	}
	cost, ok := usage["cost"].(json.Number)
	if !ok {
		return fail()
	}
	usd, e := cost.Float64()
	if e != nil || usd < 0 || math.IsInf(usd, 0) || math.IsNaN(usd) {
		return fail()
	}
	// Current supported accounting excludes unknown iterations and server tools.
	// No nested usage may be silently ignored or double-counted.
	if value, exists := usage["iterations"]; exists && value != nil {
		if a, ok := value.([]any); !ok || len(a) > 0 {
			return fail()
		}
	}
	if value, exists := usage["server_tool_use"]; exists && value != nil {
		return fail()
	}
	total := 0
	for _, field := range []string{"input_tokens", "output_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"} {
		value, ok := usage[field].(json.Number)
		if !ok {
			return fail()
		}
		n, e := value.Int64()
		if e != nil || n < 0 || n > 100000000 {
			return fail()
		}
		total += int(n)
	}
	return NativeReceipt{id, model, provider, usd, total}, nil
}
