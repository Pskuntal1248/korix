package anthropicgateway

import (
	"strings"
	"testing"
)

func TestNativeNonstreamReceiptRequiresProviderCostAndAllTokenCounters(t *testing.T) {
	raw := `{"id":"msg_native_one","type":"message","role":"assistant","model":"anthropic/claude-sonnet-4","provider":"Anthropic","usage":{"cost":0.001,"input_tokens":100,"output_tokens":20,"cache_creation_input_tokens":30,"cache_read_input_tokens":40,"server_tool_use":null}}`
	r, e := ParseNativeReceipt([]byte(raw), "anthropic/claude-sonnet-4", "Anthropic")
	if e != nil || r.Tokens != 190 || r.USD != .001 || r.MessageID != "msg_native_one" {
		t.Fatal(r, e)
	}
	for _, bad := range []string{strings.Replace(raw, `"cost":0.001`, `"cost":null`, 1), strings.Replace(raw, `"cost":0.001,`, ``, 1), strings.Replace(raw, `"cache_read_input_tokens":40`, `"cache_read_input_tokens":null`, 1), strings.Replace(raw, `"Anthropic"`, `"other"`, 1), strings.Replace(raw, `"msg_native_one"`, `"gen-fabricated"`, 1), strings.Replace(raw, `"server_tool_use":null`, `"server_tool_use":{"web_search_requests":1}`, 1), strings.Replace(raw, `"cost":0.001`, `"cost":0.001,"cost":0`, 1), raw + `{}`} {
		if _, e := ParseNativeReceipt([]byte(bad), "anthropic/claude-sonnet-4", "Anthropic"); e == nil {
			t.Fatal("unknown native usage accepted")
		}
	}
}
