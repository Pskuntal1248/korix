package anthropicgateway

import (
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"math"
)

// PricePolicy contains operator-reviewed route/model context and MAXIMUM rates,
// including applicable cache-write/long-context/tier modifiers. It is never
// inferred from a generic list price or the client's reported total_cost_usd.
// No default policy or price is supplied. Production route verification remains
// separate; this strict text-only subset is not full Claude feature support.
type PricePolicy struct {
	Model                                                            string
	ContextTokens, MaxOutputTokens                                   int
	InputUSDPerMillion, CacheWriteUSDPerMillion, OutputUSDPerMillion float64
}

func (p PricePolicy) Admission() (Admission, error) {
	rates := []float64{p.InputUSDPerMillion, p.CacheWriteUSDPerMillion, p.OutputUSDPerMillion}
	for _, r := range rates {
		if r <= 0 || math.IsNaN(r) || math.IsInf(r, 0) {
			return nil, errors.New("verified positive finite maximum route prices required")
		}
	}
	if p.Model == "" || p.ContextTokens < 2 || p.ContextTokens > 10000000 || p.MaxOutputTokens < 1 || p.MaxOutputTokens >= p.ContextTokens {
		return nil, errors.New("explicit verified model/context/output limits required")
	}
	return func(raw []byte) (Request, error) {
		fail := func() (Request, error) {
			return Request{}, errors.New("native request outside verified text-only price policy")
		}
		value, e := jsonoracle.Decode(string(raw))
		object, ok := value.(map[string]any)
		if e != nil || !ok || object["model"] != p.Model || len(raw) > 262144 {
			return fail()
		}
		allowed := map[string]bool{"model": true, "max_tokens": true, "system": true, "messages": true, "tools": true, "stream": true, "thinking": true, "context_management": true, "metadata": true, "tool_choice": true}
		for key := range object {
			if !allowed[key] {
				return fail()
			}
		}
		n, ok := object["max_tokens"].(json.Number)
		if !ok {
			return fail()
		}
		out, e := n.Int64()
		if e != nil || out < 1 || out > int64(p.MaxOutputTokens) {
			return fail()
		}
		if stream, ok := object["stream"].(bool); !ok || !stream {
			return fail()
		}
		messages, ok := object["messages"].([]any)
		if !ok || len(messages) == 0 {
			return fail()
		}
		// Reject special billable media/server-native tools; only ordinary client
		// function tools are accepted. Never skip an unknown pricing dimension.
		if tools, exists := object["tools"]; exists {
			list, ok := tools.([]any)
			if !ok || len(list) > 64 {
				return fail()
			}
			for _, tool := range list {
				t, ok := tool.(map[string]any)
				if !ok || t["type"] != nil {
					return fail()
				}
				if _, ok := t["name"].(string); !ok {
					return fail()
				}
			}
		}
		var validate func(any) bool
		validate = func(value any) bool {
			switch v := value.(type) {
			case map[string]any:
				if typ, exists := v["type"]; exists {
					switch typ {
					case "text", "tool_use", "tool_result", "thinking", "redacted_thinking", "ephemeral", "enabled", "disabled", "auto", "tool", "clear_thinking_20251015":
					default:
						return false
					}
				}
				for _, child := range v {
					if !validate(child) {
						return false
					}
				}
			case []any:
				for _, child := range v {
					if !validate(child) {
						return false
					}
				}
			}
			return true
		}
		if !validate(object["system"]) || !validate(messages) {
			return fail()
		}
		if thinking, exists := object["thinking"]; exists {
			t, ok := thinking.(map[string]any)
			if !ok {
				return fail()
			}
			switch t["type"] {
			case "disabled":
			case "enabled":
				n, ok := t["budget_tokens"].(json.Number)
				if !ok {
					return fail()
				}
				budget, e := n.Int64()
				if e != nil || budget < 1 || budget >= out {
					return fail()
				}
			default:
				return fail()
			}
		}
		// Reserve the ENTIRE reviewed context at the highest input/cache-write rate,
		// plus max output. This is deliberately conservative, not token estimation.
		// Provider context enforcement and reviewed modifiers must hold for the route.
		rate := math.Max(p.InputUSDPerMillion, p.CacheWriteUSDPerMillion)
		usd := (float64(p.ContextTokens)*rate + float64(out)*p.OutputUSDPerMillion) / 1e6
		if math.IsInf(usd, 0) || usd <= 0 {
			return fail()
		}
		return Request{Body: append([]byte(nil), raw...), WorstUSD: usd, WorstTokens: p.ContextTokens + int(out)}, nil
	}, nil
}
