package localapi

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"time"
)

const ExportVersion = "korix/history-export-v1alpha1"

type ExportCoverage struct {
	Terminal           bool   `json:"terminal"`
	ResultAvailable    bool   `json:"result_available"`
	Cleanup            string `json:"cleanup"`
	EventCount         int    `json:"event_count"`
	LastSequence       uint64 `json:"last_sequence"`
	CompleteRawHistory bool   `json:"complete_raw_history"`
	OmittedPayloads    int    `json:"omitted_payloads"`
}
type HistoryExport struct {
	Actions     *ActionTimeline  `json:"actions,omitempty"`
	APIVersion  string           `json:"api_version"`
	CapturedAt  time.Time        `json:"captured_at"`
	Run         runstore.Record  `json:"run"`
	Events      []runstore.Event `json:"events"`
	Coverage    ExportCoverage   `json:"coverage"`
	Limitations []string         `json:"limitations"`
}

func exportHistory(row runstore.Record, events []runstore.Event) HistoryExport {
	out := HistoryExport{APIVersion: ExportVersion, CapturedAt: time.Now().UTC(), Run: safeRecord(row), Events: []runstore.Event{}, Limitations: []string{
		"point-in-time owner-local summary, not a reproducibility or continuous-health proof",
		"raw logs, prompts, tool arguments/outputs, config values, hidden checks and source bytes omitted",
		"model usage absent means unknown, not zero; reported cost is not an invoice",
		"interrupted attempts are not resumed; cleanup is only the recorded controller confirmation",
	}}
	out.Coverage.Terminal = row.State != "accepted" && row.State != "running" && row.State != "cancelling"
	out.Coverage.ResultAvailable = len(out.Run.Result) > 0 && string(out.Run.Result) != "null"
	out.Coverage.Cleanup = row.Cleanup
	for _, ev := range events {
		switch ev.Type {
		case "phase.started", "phase.ended", "phase.sample":
			ev = safeEvent(ev)
			var p map[string]json.RawMessage
			if json.Unmarshal(ev.Payload, &p) == nil {
				delete(p, "reason")
				for key, allowed := range map[string][]string{
					"phase":  {"fresh-post-repair-work", "fresh-post-repair-grade", "setup", "baseline", "inject", "manifest", "fault-preservation", "agent", "observe", "grade", "teardown", "workload", "during-workload", "acknowledged-work", "fault-acknowledged-work", "fault-work-preservation", "during-repair-acknowledged-work", "during-write-reconciliation", "recovery-snapshot", "restart-probe", "restart-probe-grade"},
					"status": {"ok", "failed", "started", "ended", ""}, "class": {"environment", "app", "agent", "unknown", ""}, "event": {"start", "end", "sample"},
				} {
					if raw, ok := p[key]; ok {
						var v string
						valid := json.Unmarshal(raw, &v) == nil
						found := false
						for _, x := range allowed {
							found = found || v == x
						}
						if !valid || !found {
							p[key] = json.RawMessage(`"withheld"`)
						}
					}
				}
				ev.Payload, _ = json.Marshal(p)
			} else {
				ev.Payload = nil
				out.Coverage.OmittedPayloads++
			}
		case "runtime.reconciled":
			ev.Payload = nil
		case "run.accepted", "run.started", "cancel.requested":
			ev.Payload = nil
		case "result.ready", "run.finished", "run.interrupted":
			var p struct {
				State   string `json:"state,omitempty"`
				Cleanup string `json:"cleanup,omitempty"`
			}
			if json.Unmarshal(ev.Payload, &p) == nil {
				switch p.State {
				case "accepted", "running", "cancelling", "passed", "failed", "unscored", "cancelled", "interrupted", "":
				default:
					p.State = "unknown"
				}
				switch p.Cleanup {
				case "pending", "unknown", "complete", "failed", "":
				default:
					p.Cleanup = "unknown"
				}
				ev.Payload, _ = json.Marshal(p)
			} else {
				ev.Payload = nil
				out.Coverage.OmittedPayloads++
			}
		default:
			ev.Type = "unrecognized"
			ev.Payload = nil
			out.Coverage.OmittedPayloads++
		}
		out.Events = append(out.Events, ev)
		out.Coverage.LastSequence = ev.Seq
	}
	out.Coverage.EventCount = len(out.Events)
	if !out.Coverage.Terminal {
		out.Limitations = append(out.Limitations, "run still active at capture; events and result may change")
	}
	if !out.Coverage.ResultAvailable {
		out.Limitations = append(out.Limitations, "engine result unavailable; no successful verdict is inferred")
	}
	return out
}
