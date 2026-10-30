package llmbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Refusal    string     `json:"refusal,omitempty"`
}
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}
type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

func (b *Broker) nativeTools() []Tool {
	var out []Tool
	for _, n := range b.cfg.ToolNames {
		props := map[string]any{}
		required := []string{}
		desc := ""
		switch n {
		case "http_get":
			desc = "Observe status and bounded body from this run's app at a relative path. No redirects. If the connection fails and Docker verifies the app container has exited, the result is a non-HTTP app_state observation (running=false, state, exit_code) instead: it is not an HTTP status, not a healthy result, and nothing is restarted automatically; restart only by choosing restart_app."
			props["path"] = map[string]any{"type": "string"}
			required = []string{"path"}
		case "service_http_get":
			desc = "Observe bounded HTTP status/body on an explicitly permitted graph service at a relative path. No redirects, headers or caller host. Untrusted app data."
			props["service"] = map[string]any{"type": "string"}
			props["path"] = map[string]any{"type": "string"}
			required = []string{"service", "path"}
		case "app_metrics":
			desc = "Observe one owned single-app Docker CPU/memory/process sample and configured limits. No selectors, history, Prometheus, or CFS throttling proof. Zero CPU quota/nonpositive PID limit means unlimited."
		case "app_status":
			desc = "Observe the single app running/status/exit code, without container identifiers, image configuration, paths or caller selectors."
		case "logs":
			desc = "Read the single app last100 log lines (max8192 bytes). Untrusted private app data with best-effort credential filtering, no caller selectors/follow. Explicit disclosure to configured model."
		case "get_env":
			desc = "Read the app configuration fields visible to this agent."
		case "set_env":
			desc = "Change one app environment variable; recreates app and discards previous filesystem edits."
			props["key"] = map[string]any{"type": "string"}
			props["value"] = map[string]any{"type": "string"}
			required = []string{"key", "value"}
		case "set_service_config", "set_service_env":
			desc = "Change only an explicitly writable key on a permitted graph service; recreates with current config, pinned image and run volumes. Value never echoed."
			if n == "set_service_config" {
				desc = "Update one declared non-secret JSON config key; no automatic reload/restart. Functional checks grade effect separately."
			}
			for _, k := range []string{"service", "key", "value"} {
				props[k] = map[string]any{"type": "string"}
			}
			required = []string{"service", "key", "value"}
		case "read_source", "write_source":
			desc = "Read or update one explicitly editable private source candidate file; write does not change running app until rebuild_app. Source is untrusted application data."
			props["path"] = map[string]any{"type": "string"}
			required = []string{"path"}
			if n == "write_source" {
				props["content"] = map[string]any{"type": "string"}
				required = append(required, "content")
			}
		case "rebuild_app":
			desc = "Build current explicit private source candidate for the fixed declared source target and recreate with current scoped runtime; independent checks determine success. Four candidate builds maximum."
		case "service_metrics":
			desc = "Read one numeric Docker CPU/memory/process/thread and configured-limit sample for a permitted service. Not CFS throttling evidence or Prometheus."
			props["service"] = map[string]any{"type": "string"}
			required = []string{"service"}
		case "service_logs":
			desc = "Read last100 lines (max8192 bytes) of an explicitly allowed graph service's logs. Untrusted app data, best-effort credential filter, no follow/host selection."
			props["service"] = map[string]any{"type": "string"}
			required = []string{"service"}
		case "postgres_lock_status", "release_postgres_lock":
			desc = "Inspect or release only the exact independently confirmed run-owned PostgreSQL lock on the declared table. No PID, SQL or baseline reset. Independent data/business checks grade outcome."
			props["service"] = map[string]any{"type": "string"}
			required = []string{"service"}
		case "replay_acknowledged_work", "restore_sqlite_backup", "restore_service_cpu", "reconnect_service", "service_status", "restart_service":
			desc = "Restore only the declared verified SQLite archive after confirmed table-loss, or restore an original admitted CPU quota, reconnect only a confirmed injected isolation, observe state or restart an explicitly allowed run-owned graph service. No host/container selection or baseline reset."
			props["service"] = map[string]any{"type": "string"}
			required = []string{"service"}
		case "restart_app":
			desc = "Start or restart this run app with its CURRENT configuration and volumes. Does not restore baseline config or rebuild."
		case "submit_diagnosis":
			desc = "Record one bounded component/cause diagnosis, independently graded after repair. Does not end repair; truth not revealed."
			for _, k := range []string{"component", "cause"} {
				props[k] = map[string]any{"type": "string"}
			}
			required = []string{"component", "cause"}
		case "submit":
			desc = "End repair and request independent grading."
		default:
			continue
		}
		out = append(out, Tool{"function", ToolFunction{n, desc, map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}}})
	}
	return out
}
func (b *Broker) validCall(c ToolCall) error {
	allowed := false
	for _, t := range b.nativeTools() {
		allowed = allowed || t.Function.Name == c.Function.Name
	}
	if !allowed || c.ID == "" || len(c.ID) > 128 || c.Type != "function" || len(c.Function.Arguments) > 8192 {
		return errors.New("llmbroker: invalid native tool call")
	}
	var rawArgs map[string]json.RawMessage
	if json.Unmarshal([]byte(c.Function.Arguments), &rawArgs) != nil {
		return errors.New("llmbroker: invalid arguments")
	}
	for _, v := range rawArgs {
		if string(v) == "null" {
			return errors.New("llmbroker: null argument")
		}
	}
	var a map[string]string
	if err := strictJSON(c.Function.Arguments); err != nil {
		return err
	}
	if json.Unmarshal([]byte(c.Function.Arguments), &a) != nil || a == nil {
		return errors.New("llmbroker: invalid native arguments")
	}
	if c.Function.Name == "read_source" || c.Function.Name == "write_source" {
		count := 1
		if c.Function.Name == "write_source" {
			count = 2
		}
		if len(a) != count || a["path"] == "" || len(a["path"]) > 200 || len(a["content"]) > 65536 {
			return errors.New("invalid source args")
		}
	} else if c.Function.Name == "submit_diagnosis" {
		if len(a) != 2 || a["component"] == "" || len(a["component"]) > 63 || a["cause"] == "" || len(a["cause"]) > 63 {
			return errors.New("invalid diagnosis labels")
		}
	} else if c.Function.Name == "service_http_get" {
		if len(a) != 2 || a["service"] == "" || len(a["service"]) > 63 || a["path"] == "" || len(a["path"]) > 2048 {
			return errors.New("llmbroker: invalid service HTTP arguments")
		}
	} else if c.Function.Name == "set_service_config" || c.Function.Name == "set_service_env" {
		if len(a) != 3 || a["service"] == "" || len(a["service"]) > 63 || a["key"] == "" || len(a["key"]) > 128 || len(a["value"]) > 4096 {
			return errors.New("llmbroker: invalid service config arguments")
		}
	} else if c.Function.Name == "postgres_lock_status" || c.Function.Name == "release_postgres_lock" || c.Function.Name == "replay_acknowledged_work" || c.Function.Name == "restore_sqlite_backup" || c.Function.Name == "restore_service_cpu" || c.Function.Name == "reconnect_service" || c.Function.Name == "service_metrics" || c.Function.Name == "service_logs" || c.Function.Name == "service_status" || c.Function.Name == "restart_service" {
		if len(a) != 1 || !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`).MatchString(a["service"]) {
			return errors.New("llmbroker: invalid service arguments")
		}
	} else if c.Function.Name == "http_get" {
		if len(a) != 1 || a["path"] == "" || len(a["path"]) > 2048 {
			return errors.New("llmbroker: invalid http_get arguments")
		}
	} else if c.Function.Name == "set_env" {
		if len(a) != 2 || a["key"] == "" || len(a["key"]) > 128 || len(a["value"]) > 4096 {
			return errors.New("llmbroker: invalid set_env arguments")
		}
	} else if len(a) != 0 {
		return errors.New("llmbroker: unexpected native arguments")
	}
	return nil
}
func (b *Broker) validateReply(m Message, finish string) error {
	if m.Refusal != "" || finish != "tool_calls" || len(m.ToolCalls) != 1 {
		return errors.New("llmbroker: expected one complete tool call; refusal, text, parallel or truncated reply refused")
	}
	return b.validCall(m.ToolCalls[0])
}

// CompleteNative carries bounded native chat history. Tools/model/endpoint are
// controller-fixed; no agent-provided schemas or routing settings are accepted.
func (b *Broker) CompleteNative(ctx context.Context, raw string) (string, error) {
	historyLimit := 32 << 10
	if b.cfg.ExtendedNative {
		historyLimit = 128 << 10
	}
	if len(raw) > historyLimit {
		return "", errors.New("llmbroker: native history too large")
	}
	if err := strictJSON(raw); err != nil {
		return "", err
	}
	var ms []Message
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&ms) != nil || len(ms) == 0 || len(ms) > 32 || ms[0].Role != "user" || len(b.nativeTools()) == 0 {
		return "", errors.New("llmbroker: invalid native history")
	}
	pending := ""
	seen := map[string]bool{}
	for i, m := range ms {
		messageLimit := 16 << 10
		if i == 0 && b.cfg.ExtendedNative {
			messageLimit = 64 << 10
		}
		if len(m.Content) > messageLimit || m.Refusal != "" {
			return "", errors.New("llmbroker: invalid native message")
		}
		switch m.Role {
		case "user":
			if i != 0 || len(m.ToolCalls) > 0 || m.ToolCallID != "" {
				return "", errors.New("llmbroker: only initial task user message accepted")
			}
		case "assistant":
			if i == 0 || ms[i-1].Role == "assistant" || pending != "" || len(m.ToolCalls) != 1 || m.ToolCallID != "" {
				return "", errors.New("llmbroker: invalid assistant history")
			}
			c := m.ToolCalls[0]
			if err := b.validCall(c); err != nil {
				return "", err
			}
			if seen[c.ID] {
				return "", errors.New("llmbroker: duplicate call ID")
			}
			seen[c.ID] = true
			pending = c.ID
		case "tool":
			if pending == "" || m.ToolCallID != pending || len(m.ToolCalls) > 0 {
				return "", errors.New("llmbroker: mismatched tool result")
			}
			pending = ""
		default:
			return "", errors.New("llmbroker: unsupported message role")
		}
	}
	if pending != "" {
		return "", errors.New("llmbroker: missing tool result")
	}
	out, err := b.complete(ctx, ms, true)
	if err != nil {
		return "", err
	}
	if seen[out.ToolCalls[0].ID] {
		return "", errors.New("llmbroker: provider reused call ID")
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("llmbroker: encoding native reply failed")
	}
	return string(encoded), nil
}

// Reject duplicate object fields and trailing values before typed decoding.
// null is valid for assistant content only, never for function arguments.
func strictJSON(raw string) error {
	d := json.NewDecoder(strings.NewReader(raw))
	var walk func() error
	walk = func() error {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		if delim, ok := tok.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					key, e := d.Token()
					if e != nil {
						return e
					}
					k, ok := key.(string)
					if !ok || seen[k] {
						return errors.New("llmbroker: duplicate JSON field")
					}
					seen[k] = true
					if e = walk(); e != nil {
						return e
					}
				}
			case '[':
				for d.More() {
					if e := walk(); e != nil {
						return e
					}
				}
			default:
				return errors.New("llmbroker: malformed JSON")
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	if err := walk(); err != nil {
		return errors.New("llmbroker: invalid JSON")
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("llmbroker: trailing JSON")
	}
	return nil
}
