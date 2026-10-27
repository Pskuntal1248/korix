package localapi

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/runstore"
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
	for _, k := range []string{"baseline", "fault_verdict", "verdict", "preservation"} {
		if b := source[k]; len(b) > 0 {
			var v map[string]json.RawMessage
			if json.Unmarshal(b, &v) == nil {
				small := map[string]json.RawMessage{}
				for _, field := range []string{"passed", "score", "max_score"} {
					if v[field] != nil {
						small[field] = v[field]
					}
				}
				out[k], _ = json.Marshal(small)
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
