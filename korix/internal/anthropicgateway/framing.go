package anthropicgateway

import (
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"strings"
)

// validateNativeStream refuses truncated/error/duplicate-terminal streams before
// any tool-bearing data can be returned. Exact original bytes remain unchanged.
func validateNativeStream(raw []byte, model string) error {
	fail := func() error { return errors.New("complete native stream framing required") }
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasSuffix(text, "\n\n") {
		return fail()
	}
	started, delta, stopped := false, false, false
	active := map[int]bool{}
	nextIndex := 0
	index := func(obj map[string]any) (int, bool) {
		n, ok := obj["index"].(json.Number)
		if !ok {
			return 0, false
		}
		i, e := n.Int64()
		return int(i), e == nil && i >= 0 && i < 1024
	}
	for _, frame := range strings.Split(text, "\n\n") {
		if strings.TrimSpace(frame) == "" {
			continue
		}
		event := ""
		data := []string{}
		for _, line := range strings.Split(frame, "\n") {
			if strings.HasPrefix(line, ":") {
				continue
			}
			if strings.HasPrefix(line, "event: ") {
				if event != "" {
					return fail()
				}
				event = strings.TrimPrefix(line, "event: ")
			} else if strings.HasPrefix(line, "data: ") {
				data = append(data, strings.TrimPrefix(line, "data: "))
			} else {
				return fail()
			}
		}
		if event == "" && len(data) == 0 {
			continue
		}
		if stopped || event == "" || len(data) == 0 {
			return fail()
		}
		parsed, e := jsonoracle.Decode(strings.Join(data, "\n"))
		obj, ok := parsed.(map[string]any)
		if e != nil || !ok || obj["type"] != event {
			return fail()
		}
		switch event {
		case "ping":
		case "message_start":
			if started {
				return fail()
			}
			msg, ok := obj["message"].(map[string]any)
			if !ok || msg["model"] != model || msg["type"] != "message" || msg["role"] != "assistant" {
				return fail()
			}
			started = true
		case "content_block_start":
			i, ok := index(obj)
			if !started || delta || !ok || i != nextIndex {
				return fail()
			}
			nextIndex++
			active[i] = true
			block, ok := obj["content_block"].(map[string]any)
			if !ok {
				return fail()
			}
			switch block["type"] {
			case "text", "tool_use", "thinking", "redacted_thinking":
			default:
				return fail()
			}
		case "content_block_delta":
			i, ok := index(obj)
			if !started || delta || !ok || !active[i] {
				return fail()
			}
			d, ok := obj["delta"].(map[string]any)
			if !ok {
				return fail()
			}
			switch d["type"] {
			case "text_delta", "input_json_delta", "thinking_delta", "signature_delta":
			default:
				return fail()
			}
		case "content_block_stop":
			i, ok := index(obj)
			if !started || delta || !ok || !active[i] {
				return fail()
			}
			delete(active, i)
		case "message_delta":
			if !started || delta || len(active) != 0 {
				return fail()
			}
			d, ok := obj["delta"].(map[string]any)
			if !ok || (d["stop_reason"] != "end_turn" && d["stop_reason"] != "tool_use") {
				return fail()
			}
			delta = true
		case "message_stop":
			if !started || !delta {
				return fail()
			}
			stopped = true
		default:
			return fail()
		}
	}
	if !stopped {
		return fail()
	}
	return nil
}
