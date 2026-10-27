package localapi

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"time"
)

// The private engine artifact may contain untrusted bodies/logs/config values.
// Browser history only receives allowlisted summary fields until a reviewed
// field-level log/config evidence redactor exists. Missing detail is explicit.
func safeResult(raw json.RawMessage) json.RawMessage {
	var source map[string]json.RawMessage
	if json.Unmarshal(raw, &source) != nil {
		return nil
	}
	out := map[string]json.RawMessage{}
	for _, k := range []string{"mode", "passed", "scored", "class", "reason", "fault_manifested"} {
		if b := source[k]; len(b) > 0 {
			out[k] = b
		}
	}
	if b := source["model_usage"]; len(b) > 0 {
		var u llmbroker.Usage
		if json.Unmarshal(b, &u) == nil {
			out["model_usage"], _ = json.Marshal(u)
		}
	}
	if b := source["tool_actions"]; len(b) > 0 {
		var rows []gateway.Action
		if json.Unmarshal(b, &rows) == nil {
			safe := []gateway.Action{}
			for _, a := range rows {
				switch a.Tool {
				case "service_status", "restart_service", "restart_app", "http_get", "get_env", "set_env", "submit", "llm", "llm_native", "logs", "shell", "read_file", "write_file", "unknown":
				default:
					a.Tool = "unknown"
				}
				if a.Stage != "started" && a.Stage != "ended" {
					a.Stage = "unknown"
				}
				if _, e := time.Parse(time.RFC3339Nano, a.At); e != nil {
					a.At = ""
				}
				safe = append(safe, a)
			}
			out["tool_actions"], _ = json.Marshal(safe)
		}
	}

	for _, k := range []string{"baseline", "fault_verdict", "verdict", "preservation"} {
		if b := source[k]; len(b) > 0 {
			var v checks.Verdict
			if json.Unmarshal(b, &v) == nil {
				rows := []map[string]any{}
				for i, r := range v.Results {
					reason := r.Reason
					switch reason {
					case "", "json_mismatch", "records_mismatch", "body_oversized", "body_unreadable", "bad_request", "wrong_status", "no_exec", "nonzero_exit", "unknown_check", "sustain_not_reached", "http_status", "body_mismatch", "unreachable", "infra_error", "app_not_running", "command_failed", "sustain_failed", "unsupported_check":
					default:
						reason = "withheld"
					}
					rows = append(rows, map[string]any{"index": i, "passed": r.Passed, "reason": reason, "weight": r.Weight, "elapsed": r.Elapsed})
				}
				out[k], _ = json.Marshal(map[string]any{"passed": v.Passed, "score": v.Score, "results": rows, "infrastructure_errors": len(v.Infra)})
			}
		}
	}

	out["detail_redacted"] = json.RawMessage("true")
	b, _ := json.Marshal(out)
	return b
}
func safeRecord(r runstore.Record) runstore.Record {
	r.RequestKey = ""
	r.Result = safeResult(r.Result)
	r.MissingEvidence = append(r.MissingEvidence, "browser raw logs/tool outputs/config values withheld pending safe redaction")
	return r
}
func safeEvent(e runstore.Event) runstore.Event {
	if e.Type == "phase.started" || e.Type == "phase.ended" {
		var p map[string]json.RawMessage
		if json.Unmarshal(e.Payload, &p) == nil {
			out := map[string]json.RawMessage{}
			for _, k := range []string{"phase", "event", "wall", "mono_ms", "status", "class", "reason", "seconds"} {
				if p[k] != nil {
					out[k] = p[k]
				}
			}
			e.Payload, _ = json.Marshal(out)
		}
	}
	return e
}
