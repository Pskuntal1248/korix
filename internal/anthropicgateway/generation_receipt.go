package anthropicgateway

import (
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"math"
	"net/http"
	"regexp"
)

// GenerationIdentity uses the documented native Messages response header. It
// never derives a gen-* value from an Anthropic msg_* response body or cache
// source ID. Every request, including cache hits, must have a unique identity.
func GenerationIdentity(headers http.Header) (string, error) {
	values := headers.Values("X-Generation-Id")
	if len(values) != 1 || !regexp.MustCompile(`^gen-[0-9A-Za-z-]{1,124}$`).MatchString(values[0]) {
		return "", errors.New("unique provider generation header required")
	}
	return values[0], nil
}

// ParseGenerationReceipt matches GET /generation to the header identity and
// operator-pinned model/provider. This narrow text, non-BYOK route refuses
// cancelled, special-media, unknown finish and incomplete token receipts.
// Token inclusion differs by route and is not proven here. Keep the full
// caller reservation when settling this receipt until inclusion is verified;
// Tokens is a reported base count, NOT authority to release aggregate tokens.
func ParseGenerationReceipt(raw []byte, id, model, provider string) (Receipt, error) {
	fail := func() (Receipt, error) {
		return Receipt{}, errors.New("generation billed receipt missing or outside verified route")
	}
	if !regexp.MustCompile(`^gen-[0-9A-Za-z-]{1,124}$`).MatchString(id) || provider != "Anthropic" {
		return fail()
	}
	parsed, e := jsonoracle.Decode(string(raw))
	root, ok := parsed.(map[string]any)
	if e != nil || !ok {
		return fail()
	}
	data, ok := root["data"].(map[string]any)
	if !ok {
		return fail()
	}
	if data["id"] != id || data["model"] != model || data["provider_name"] != provider || data["cancelled"] != false || data["is_byok"] != false || data["streamed"] != true {
		return fail()
	}
	switch data["finish_reason"] {
	case "stop", "tool_calls":
	default:
		return fail()
	}
	cost, ok := data["total_cost"].(json.Number)
	if !ok {
		return fail()
	}
	usd, e := cost.Float64()
	if e != nil || usd < 0 || math.IsNaN(usd) || math.IsInf(usd, 0) {
		return fail()
	}
	total := 0
	for _, field := range []string{"native_tokens_prompt", "native_tokens_completion"} {
		value, ok := data[field].(json.Number)
		if !ok {
			return fail()
		}
		n, e := value.Int64()
		if e != nil || n < 0 || n > 100000000 {
			return fail()
		}
		total += int(n)
	}
	for _, field := range []string{"native_tokens_cached", "native_tokens_reasoning"} {
		if v, exists := data[field]; exists && v != nil {
			n, ok := v.(json.Number)
			if !ok {
				return fail()
			}
			i, e := n.Int64()
			if e != nil || i < 0 || i > 100000000 {
				return fail()
			}
		}
	}
	for _, field := range []string{"num_input_audio_prompt", "num_media_prompt", "num_media_completion", "native_tokens_completion_images", "num_search_results", "num_fetches"} {
		if v, exists := data[field]; exists && v != nil {
			value, ok := v.(json.Number)
			if !ok {
				return fail()
			}
			n, e := value.Int64()
			if e != nil || n != 0 {
				return fail()
			}
		}
	}
	return Receipt{id, usd, total, model, provider}, nil
}
