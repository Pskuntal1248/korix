package localapi

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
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
	if b := source["stability"]; len(b) > 0 {
		var v struct {
			Planned  int  `json:"planned"`
			Samples  int  `json:"samples"`
			Verified bool `json:"verified"`
			Passed   bool `json:"passed"`
		}
		if json.Unmarshal(b, &v) == nil && v.Planned >= 2 && v.Planned <= 10 && v.Samples >= 0 && v.Samples <= v.Planned {
			out["stability"], _ = json.Marshal(v)
		}
	}
	if b := source["source_repair"]; len(b) > 0 {
		var v sourcerepair.Summary
		if json.Unmarshal(b, &v) == nil && v.Builds >= 0 && v.Builds <= 4 && v.Deployments >= 0 && v.Deployments <= v.Builds {
			out["source_repair"], _ = json.Marshal(v)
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
	for _, key := range []string{"acknowledged_work", "fresh_work"} {
		if b := source[key]; len(b) > 0 {
			var v struct {
				Planned      int  `json:"planned"`
				Acknowledged int  `json:"acknowledged"`
				Verified     bool `json:"verified"`
				Passed       bool `json:"passed"`
			}
			if json.Unmarshal(b, &v) == nil && v.Planned >= 0 && v.Planned <= 10 && v.Acknowledged >= 0 && v.Acknowledged <= v.Planned {
				out[key], _ = json.Marshal(v)
			}
		}
	}
	for _, key := range []string{"data_verification", "fault_data_verification"} {
		if b := source[key]; len(b) > 0 {
			var v struct {
				Verified              bool `json:"verified"`
				Passed                bool `json:"passed"`
				TablesChecked         int  `json:"tables_checked"`
				TemporarilyUnobserved int  `json:"temporarily_unobserved,omitempty"`
				FaultScope            *struct {
					Verified              bool `json:"verified"`
					Passed                bool `json:"passed"`
					TablesChecked         int  `json:"tables_checked"`
					TemporarilyUnobserved int  `json:"temporarily_unobserved"`
				} `json:"fault_scope,omitempty"`
			}
			if json.Unmarshal(b, &v) == nil && v.TablesChecked >= 0 && v.TablesChecked <= 8 && v.TemporarilyUnobserved >= 0 && v.TemporarilyUnobserved <= 1 {
				if v.FaultScope != nil && (key != "fault_data_verification" || v.Verified || v.Passed || v.FaultScope.TablesChecked < 1 || v.FaultScope.TablesChecked > 7 || v.FaultScope.TemporarilyUnobserved != 1) {
					continue
				}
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
	if b := source["fault_work_checkpoint"]; len(b) > 0 {
		if summary := safeWorkCheckpoint(b); summary != nil {
			out["fault_work_checkpoint"] = summary
		}
	}
	for _, field := range []string{"service_liveness", "service_readiness"} {
		if b := source[field]; len(b) > 0 && string(b) != "null" {
			var v struct {
				Verified        bool `json:"verified"`
				Passed          bool `json:"passed"`
				ServicesChecked int  `json:"services_checked"`
			}
			if json.Unmarshal(b, &v) == nil && v.ServicesChecked >= 0 && v.ServicesChecked <= 4 {
				out[field], _ = json.Marshal(v)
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
				case "postgres_lock_status", "release_postgres_lock", "replay_acknowledged_work", "restore_sqlite_backup", "submit_diagnosis", "set_service_config", "set_service_env", "service_http_get", "read_source", "write_source", "rebuild_app", "service_metrics", "service_logs", "reconnect_service", "restore_service_cpu", "service_status", "restart_service", "restart_app", "http_get", "get_env", "set_env", "submit", "llm", "llm_native", "logs", "shell", "read_file", "write_file", "unknown":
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

	if b := source["during_workload"]; len(b) > 0 && string(b) != "null" {
		var v struct {
			Verified        bool `json:"verified"`
			Samples         int  `json:"samples"`
			Requests        int  `json:"requests"`
			Failed          int  `json:"failed"`
			BudgetExhausted bool `json:"budget_exhausted"`
			Stopped         bool `json:"stopped"`
		}
		if json.Unmarshal(b, &v) == nil && v.Samples >= 0 && v.Samples <= 120 && v.Requests >= 0 && v.Requests <= 480 && v.Failed >= 0 && v.Failed <= v.Requests {
			out["during_workload"], _ = json.Marshal(v)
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
	if e.Type == "phase.started" || e.Type == "phase.ended" || e.Type == "phase.sample" {
		var p map[string]json.RawMessage
		if json.Unmarshal(e.Payload, &p) == nil {
			out := map[string]json.RawMessage{}
			for _, k := range []string{"phase", "event", "wall", "mono_ms", "status", "class", "reason", "seconds", "sample", "requests", "failed"} {
				if p[k] != nil {
					out[k] = p[k]
				}
			}
			e.Payload, _ = json.Marshal(out)
		}
	}
	return e
}

// Keep missing nested verdicts missing. A partial checkpoint is not a pass.
func safeWorkCheckpoint(b json.RawMessage) json.RawMessage {
	var raw struct {
		Verified       bool            `json:"verified"`
		Passed         bool            `json:"passed"`
		SymptomPresent bool            `json:"symptom_present"`
		Verdict        json.RawMessage `json:"verdict"`
		Preservation   json.RawMessage `json:"preservation"`
		Data           json.RawMessage `json:"data"`
		Runtime        json.RawMessage `json:"runtime"`
	}
	if string(b) == "null" || json.Unmarshal(b, &raw) != nil {
		return nil
	}
	summary := map[string]any{"verified": raw.Verified, "passed": raw.Passed, "symptom_present": raw.SymptomPresent}
	for name, body := range map[string]json.RawMessage{"functional": raw.Verdict, "preservation": raw.Preservation} {
		if len(body) == 0 || string(body) == "null" {
			continue
		}
		var v struct {
			Passed  bool              `json:"passed"`
			Results []json.RawMessage `json:"results"`
			Infra   []json.RawMessage `json:"infra_errors"`
		}
		if json.Unmarshal(body, &v) == nil && len(v.Results) <= 128 && len(v.Infra) <= 128 {
			summary[name] = map[string]any{"passed": v.Passed, "checks_count": len(v.Results), "infrastructure_errors": len(v.Infra)}
		}
	}
	if len(raw.Data) > 0 && string(raw.Data) != "null" {
		var v struct {
			Verified      bool `json:"verified"`
			Passed        bool `json:"passed"`
			TablesChecked int  `json:"tables_checked"`
		}
		if json.Unmarshal(raw.Data, &v) == nil && v.TablesChecked >= 0 && v.TablesChecked <= 8 {
			summary["data"] = v
		}
	}
	if len(raw.Runtime) > 0 && string(raw.Runtime) != "null" {
		var v struct {
			Checked bool `json:"checked"`
			Passed  bool `json:"passed"`
		}
		if json.Unmarshal(raw.Runtime, &v) == nil {
			summary["runtime"] = v
		}
	}
	out, _ := json.Marshal(summary)
	return out
}
