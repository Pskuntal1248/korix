package anthropicgateway

import (
	"net/http"
	"strings"
	"testing"
)

func TestNativeGenerationHeaderAndLookupReceiptMatchWithoutInventedID(t *testing.T) {
	h := http.Header{}
	h.Set("X-Generation-Id", "gen-native-one")
	id, e := GenerationIdentity(h)
	if e != nil {
		t.Fatal(e)
	}
	raw := `{"data":{"id":"gen-native-one","model":"anthropic/claude-sonnet-4","provider_name":"Anthropic","cancelled":false,"is_byok":false,"streamed":true,"finish_reason":"tool_calls","total_cost":0.001,"native_tokens_prompt":100,"native_tokens_completion":20,"native_tokens_cached":30,"native_tokens_reasoning":5}}`
	r, e := ParseGenerationReceipt([]byte(raw), id, "anthropic/claude-sonnet-4", "Anthropic")
	if e != nil || r.Tokens != 120 || r.USD != .001 {
		t.Fatal(r, e)
	}
	for _, bad := range []string{strings.Replace(raw, `"cancelled":false`, `"cancelled":true`, 1), strings.Replace(raw, `"is_byok":false`, `"is_byok":true`, 1), strings.Replace(raw, `"total_cost":0.001`, `"total_cost":null`, 1), strings.Replace(raw, `"Anthropic"`, `"other"`, 1), strings.Replace(raw, `"tool_calls"`, `"length"`, 1), strings.Replace(raw, `"native_tokens_prompt":100`, `"native_tokens_prompt":null`, 1), strings.Replace(raw, `"native_tokens_cached":30`, `"native_tokens_cached":-1`, 1), strings.Replace(raw, `"native_tokens_reasoning":5`, `"native_tokens_reasoning":"unknown"`, 1), strings.Replace(raw, `"streamed":true`, `"streamed":true,"num_fetches":1`, 1)} {
		if _, e := ParseGenerationReceipt([]byte(bad), id, "anthropic/claude-sonnet-4", "Anthropic"); e == nil {
			t.Fatal("unverified receipt passed")
		}
	}
	h.Add("X-Generation-Id", "gen-another")
	if _, e := GenerationIdentity(h); e == nil {
		t.Fatal("ambiguous header passed")
	}
	h.Set("X-Generation-Id", "msg_native")
	if _, e := GenerationIdentity(h); e == nil {
		t.Fatal("native message id laundered")
	}
}
