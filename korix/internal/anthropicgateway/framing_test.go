package anthropicgateway

import (
	"strings"
	"testing"
)

func TestNativeStreamRefusesUnclosedBlocksDuplicateTerminalAndError(t *testing.T) {
	model := "anthropic/claude-sonnet-4"
	start := `event: message_start
data: {"type":"message_start","message":{"type":"message","role":"assistant","model":"anthropic/claude-sonnet-4"}}

`
	block := `event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","name":"mcp__korix__submit","id":"tool-one","input":{}}}

`
	close := `event: content_block_stop
data: {"type":"content_block_stop","index":0}

`
	end := `event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"tool_use"}}

event: message_stop
data: {"type":"message_stop"}

`
	valid := start + block + close + end
	if e := validateNativeStream([]byte(valid), model); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{start + block + end, valid + end, strings.TrimSuffix(valid, "\n"), strings.Replace(valid, `"index":0`, `"index":1`, 1), strings.Replace(valid, `"tool_use"`, `"server_tool_use"`, 1), strings.Replace(valid, `"stop_reason":"tool_use"`, `"stop_reason":"max_tokens"`, 1), start + "event: error\ndata: {\"type\":\"error\"}\n\n"} {
		if validateNativeStream([]byte(bad), model) == nil {
			t.Fatal("incomplete/error stream accepted")
		}
	}
}
