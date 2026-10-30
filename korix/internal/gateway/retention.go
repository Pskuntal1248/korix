package gateway

import (
	"encoding/json"
	"regexp"
	"strings"
)

// RetentionText is a bounded best-effort filter for PRIVATE evidence, not a
// safe-to-share guarantee. It never looks up environment or credential values.
// JSON strings are traversed, including nested native tool-call arguments.
func RetentionText(s string) string { return retentionText(s, 0) }

var retentionKV = regexp.MustCompile(`(?i)([a-z0-9_.-]*(?:key|secret|token|password|passwd|credential|authorization|cookie)[a-z0-9_.-]*)(["']?\s*[=:]\s*["']?)[^\s"',;}]+`)
var retentionURL = regexp.MustCompile(`([a-z][a-z0-9+.-]*://[^/\s:@]+):[^@\s/]+@`)
var retentionAuth = regexp.MustCompile(`(?i)(bearer|basic)\s+[^\s"',;}]+`)

func retentionText(s string, depth int) string {
	if depth > 12 {
		return "<withheld: retention nesting limit>"
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if json.Valid([]byte(s)) && dec.Decode(&v) == nil {
		if _, scalar := v.(string); !scalar {
			v = retentionValue(v, depth+1)
			b, e := json.Marshal(v)
			if e == nil {
				return string(b)
			}
		}
	}
	s = retentionURL.ReplaceAllString(s, "$1:<withheld>@")
	s = retentionAuth.ReplaceAllString(s, "$1 <withheld>")
	return Scrub(retentionKV.ReplaceAllString(s, "$1$2<withheld>"))
}
func retentionValue(v any, depth int) any {
	if depth > 12 {
		return "<withheld: retention nesting limit>"
	}
	switch x := v.(type) {
	case map[string]any:
		// Native function arguments are a JSON string and can reappear in
		// every later model history. Withhold env writes even under safe keys.
		if x["name"] == ToolSetServiceConfig || x["name"] == ToolSetEnv || x["name"] == ToolSetServiceEnv {
			x["arguments"] = "<withheld: environment arguments>"
		}
		for k, y := range x {
			n := strings.ToLower(k)
			sensitive := false
			for _, part := range []string{"password", "passwd", "secret", "token", "credential", "authorization", "cookie", "api_key", "apikey", "private_key"} {
				if strings.Contains(n, part) {
					sensitive = true
				}
			}
			if sensitive {
				x[k] = "<withheld>"
			} else {
				x[k] = retentionValue(y, depth+1)
			}
		}
	case []any:
		envCalls := map[string]bool{}
		for _, item := range x {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			calls, _ := m["tool_calls"].([]any)
			for _, call := range calls {
				c, ok := call.(map[string]any)
				if !ok {
					continue
				}
				f, _ := c["function"].(map[string]any)
				if f["name"] == ToolGetEnv || f["name"] == "get_service_env" || f["name"] == "get_service_config" {
					id, _ := c["id"].(string)
					envCalls[id] = true
				}
			}
		}
		for _, item := range x {
			if m, ok := item.(map[string]any); ok && m["role"] == "tool" {
				id, _ := m["tool_call_id"].(string)
				if envCalls[id] {
					m["content"] = "<withheld: environment values>"
				}
			}
		}
		for i, y := range x {
			x[i] = retentionValue(y, depth+1)
		}
	case string:
		return retentionText(x, depth+1)
	}
	return v
}

// RetainedTrace copies before filtering: agent inputs and returned tool outputs
// must not be changed by evidence retention. Env tool values are never retained,
// including harmless values. Auth headers and broker env are outside TraceEvent.
func RetainedTrace(row TraceEvent) TraceEvent {
	if row.Request != nil {
		r := *row.Request
		r.Args = map[string]string{}
		for k, v := range row.Request.Args {
			if ((r.Tool == ToolSetServiceConfig || r.Tool == ToolSetEnv || r.Tool == ToolSetServiceEnv) && k == "value") || k == "headers" {
				r.Args[k] = "<withheld>"
			} else {
				r.Args[k] = RetentionText(v)
			}
		}
		row.Request = &r
	}
	if row.Response != nil {
		r := *row.Response
		if row.Tool == ToolGetEnv || row.Tool == "get_service_env" || row.Tool == "get_service_config" {
			r.Output = "<withheld: environment values>"
		} else {
			r.Output = RetentionText(r.Output)
		}
		r.Error = RetentionText(r.Error)
		row.Response = &r
	}
	return row
}
