package localapi

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/modelcatalog"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"reflect"
	"strings"
	"time"
)

func valueSchema(t reflect.Type) map[string]any {
	if t == reflect.TypeOf(time.Time{}) {
		return map[string]any{"type": "string", "format": "date-time"}
	}
	if t == reflect.TypeOf(json.RawMessage{}) {
		return map[string]any{"description": "structured JSON; raw private engine evidence withheld by browser projection"}
	}
	switch t.Kind() {
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Int, reflect.Int64, reflect.Uint64:
		return map[string]any{"type": "integer", "minimum": 0}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": valueSchema(t.Elem())}
	case reflect.Struct:
		p := map[string]any{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := f.Tag.Get("json")
			parts := strings.Split(tag, ",")
			name := parts[0]
			if name == "" || name == "-" || name == "request_key" {
				continue
			}
			p[name] = valueSchema(f.Type)
			if !strings.Contains(tag, "omitempty") {
				required = append(required, name)
			}
		}
		return map[string]any{"type": "object", "properties": p, "required": required, "additionalProperties": false}
	}
	return map[string]any{}
}
func Contract() any {
	return struct {
		Version  string         `json:"api_version"`
		Routes   []Route        `json:"routes"`
		Schemas  map[string]any `json:"schemas"`
		Examples map[string]any `json:"examples"`
		States   []string       `json:"states"`
		Caveats  []string       `json:"caveats"`
	}{"korix/local-api-v1alpha1", Routes, map[string]any{"runtime_inventory": valueSchema(reflect.TypeOf(execution.RuntimeInventory{})), "action_timeline": valueSchema(reflect.TypeOf(ActionTimeline{})), "history_export": valueSchema(reflect.TypeOf(HistoryExport{})), "model": valueSchema(reflect.TypeOf(modelcatalog.Model{})), "model_selection": valueSchema(reflect.TypeOf(modelcatalog.ModelSelection{})), "credential_reference": valueSchema(reflect.TypeOf(modelcatalog.CredentialReference{})), "owned_project": valueSchema(reflect.TypeOf(Project{})), "project_snapshot_spec": valueSchema(reflect.TypeOf(sourceprep.ProjectSpec{})), "project_snapshot_plan": valueSchema(reflect.TypeOf(sourceprep.ProjectPlan{})), "source_spec": valueSchema(reflect.TypeOf(sourceprep.Spec{})), "source_plan": valueSchema(reflect.TypeOf(sourceprep.Plan{})), "onboarding_profile": onboarding.ProfileSchema(), "onboarding_request": valueSchema(reflect.TypeOf(OnboardRequest{})), "onboarding_registration": valueSchema(reflect.TypeOf(Registration{})), "start_request": valueSchema(reflect.TypeOf(StartRequest{})), "run": valueSchema(reflect.TypeOf(runstore.Record{})), "event": valueSchema(reflect.TypeOf(runstore.Event{})), "error": valueSchema(reflect.TypeOf(Error{})), "experiment": valueSchema(reflect.TypeOf(Experiment{}))}, map[string]any{"start_request": StartRequest{ExperimentID: "configured-experiment"}, "error": Error{Code: "runtime_busy", Message: "another run is active", Retryable: false}, "event_payload": json.RawMessage(`{"phase":"baseline","event":"end","status":"ok"}`)}, []string{"accepted", "running", "cancelling", "passed", "failed", "unscored", "cancelled", "interrupted"}, []string{"owner-local allowlisted projects and experiments only; owned-project discover/explicit-profile/register supported; no project upload/automatic runnable import", "history/result/phase event replay and owner-local point-in-time JSON export implemented; full tool outputs/logs not exposed", "API caller-selected models forbidden; operator may bind a single-use expiring approval to an exact owned-project profile, with key-limit preflight; capability reports configuration, not remaining approval or spend authority", "benchmark unsupported; source/image/dataset fingerprints incomplete", "Authorization: Bearer required; exact Host and configured Origin checks; token never in URL", "SSE uses fetch streaming with Authorization, reconnect Last-Event-ID or after_seq", "cancel requested is not cleanup confirmation; interrupted history records unknown cleanup", "one active run per service, exclusive history-root lock; global daemon-wide concurrency not implemented", "idempotency keys persisted hashed; repeated key returns same run after restart", "responses202accepted,400invalid input,401auth,403host/origin,404missing run,409busy/cursor/result,422unavailable experiment", "source-generated JSON schemas, not an existing frontend or full OpenAPI document"}}
}
