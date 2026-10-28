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
	for _, k := range []string{"mode", "passed", "scored", "class", "reason", "fault_manifested", "repair_passed"} {
		if b := source[k]; len(b) > 0 {
			out[k] = b
		}
	}
	// Expose only independent verdict booleans/counts, never hidden labels,
	// requested records, fixture digests, tool arguments or raw runtime scope.
	if b := source["diagnosis"]; len(b) > 0 {
		var v struct {
			Verified  bool   `json:"verified"`
			Submitted bool   `json:"submitted"`
			Passed    bool   `json:"passed"`
			Reason    string `json:"reason"`
		}
		if json.Unmarshal(b, &v) == nil {
			switch v.Reason {
			case "matched", "diagnosis_missing", "diagnosis_incorrect":
			default:
				v.Reason = "withheld"
			}
			out["diagnosis"], _ = json.Marshal(v)
		}
	}
	if b := source["acknowledged_work"]; len(b) > 0 {
		var v struct {
			Planned      int  `json:"planned"`
			Acknowledged int  `json:"acknowledged"`
			Verified     bool `json:"verified"`
			Passed       bool `json:"passed"`
		}
		if json.Unmarshal(b, &v) == nil && v.Planned >= 0 && v.Planned <= 10 && v.Acknowledged >= 0 && v.Acknowledged <= v.Planned {
			out["acknowledged_work"], _ = json.Marshal(v)
		}
	}
	for _, key := range []string{"data_verification", "fault_data_verification"} {
		if b := source[key]; len(b) > 0 {
			var v struct {
				Verified      bool `json:"verified"`
				Passed        bool `json:"passed"`
				TablesChecked int  `json:"tables_checked"`
			}
			if json.Unmarshal(b, &v) == nil && v.TablesChecked >= 0 && v.TablesChecked <= 8 {
				out[key], _ = json.Marshal(v)
			}
		}
	}
	for _, key := range []string{"runtime_invariants", "fault_runtime_invariants"} {
		if b := source[key]; len(b) > 0 {
			var v struct {
				Checked bool `json:"checked"`
				Passed  bool `json:"passed"`
			}
			if json.Unmarshal(b, &v) == nil {
				out[key], _ = json.Marshal(v)
			}
		}
	}
	if b := source["restart_probe"]; len(b) > 0 {
		var v struct {
			Verified  bool              `json:"verified"`
			Passed    bool              `json:"passed"`
			Restarted []json.RawMessage `json:"restarted"`
		}
		if json.Unmarshal(b, &v) == nil && len(v.Restarted) <= 4 {
			out["restart_probe"], _ = json.Marshal(map[string]any{"verified": v.Verified, "passed": v.Passed, "restarted_count": len(v.Restarted)})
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
				case "replay_acknowledged_work", "restore_sqlite_backup", "submit_diagnosis", "set_service_config", "set_service_env", "service_http_get", "service_logs", "reconnect_service", "restore_service_cpu", "service_status", "restart_service", "restart_app", "http_get", "get_env", "set_env", "submit", "llm", "llm_native", "logs", "shell", "read_file", "write_file", "unknown":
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
