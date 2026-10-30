package localapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStructuredResultProjectionWithholdsContent(t *testing.T) {
	b := safeResult(json.RawMessage(`{"tool_actions":[{"tool":"PRIVATE","stage":"PRIVATE","occurred_at":"SECRET","output":"SECRET"}],"model_usage":{"calls":1,"provider_reported_usd":0,"cost_complete":false,"prompt":"SECRET"},"verdict":{"passed":false,"score":0,"results":[{"name":"SECRET","reason":"SECRET","detail":"SECRET","passed":false,"weight":1,"elapsed":2}]}}`))
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "PRIVATE") || !strings.Contains(string(b), `"cost_complete":false`) {
		t.Fatal(string(b))
	}
}

func TestIndependentVerdictProjectionKeepsFailuresSeparateAndWithholdsLabels(t *testing.T) {
	raw := json.RawMessage(`{"passed":false,"scored":true,"repair_passed":true,"diagnosis":{"verified":true,"submitted":true,"passed":false,"reason":"diagnosis_incorrect","component":"PRIVATE","cause":"SECRET","scope":"SECRET"},"acknowledged_work":{"planned":2,"acknowledged":2,"verified":true,"passed":true,"events":[{"state":"SECRET"}],"fixture_sha256":"SECRET"},"runtime_invariants":{"checked":true,"passed":false,"violations":["SECRET"],"scope":"SECRET"},"data_verification":{"verified":true,"passed":false,"tables_checked":1,"fixture_sha256":"SECRET"},"restart_probe":{"verified":true,"passed":true,"restarted":["PRIVATE"],"services":["PRIVATE"],"before_verdict":{"detail":"SECRET"}}}`)
	b := safeResult(raw)
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "PRIVATE") {
		t.Fatal(string(b))
	}
	var v map[string]json.RawMessage
	json.Unmarshal(b, &v)
	for _, key := range []string{"diagnosis", "repair_passed", "acknowledged_work", "runtime_invariants", "data_verification", "restart_probe"} {
		if len(v[key]) == 0 {
			t.Fatal(key, string(b))
		}
	}
	if !strings.Contains(string(b), `"repair_passed":true`) || !strings.Contains(string(b), `"diagnosis_incorrect"`) {
		t.Fatal(string(b))
	}
}

const privateCheckpointResult = `{"passed":false,"scored":false,"reason":"fault_work_constraints_unverified","fault_work_checkpoint":{"verified":false,"passed":false,"symptom_present":true,"verdict":{"passed":false,"results":[{"id":"PRIVATE","detail":"SECRET","reason":"PRIVATE"}],"infra_errors":["SECRET"]},"preservation":{"passed":true,"results":[{"id":"PRIVATE","body":"SECRET"}]},"data":{"verified":true,"passed":false,"tables_checked":1,"fixture_sha256":"SECRET","violations":["PRIVATE"]},"runtime":{"checked":true,"passed":false,"scope":"SECRET","violations":["PRIVATE"]},"extra":"SECRET"}}`

func TestFaultWorkCheckpointProjectionWithholdsPrivateContent(t *testing.T) {
	b := safeResult(json.RawMessage(privateCheckpointResult))
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "PRIVATE") {
		t.Fatal(string(b))
	}
	var r struct {
		Checkpoint struct {
			Verified, Passed bool
			Symptom          bool `json:"symptom_present"`
			Functional       struct {
				Passed bool
				Count  int `json:"checks_count"`
				Infra  int `json:"infrastructure_errors"`
			}
			Data    struct{ Verified, Passed bool }
			Runtime struct{ Checked, Passed bool }
		} `json:"fault_work_checkpoint"`
	}
	if e := json.Unmarshal(b, &r); e != nil || r.Checkpoint.Verified || r.Checkpoint.Passed || !r.Checkpoint.Symptom || r.Checkpoint.Functional.Count != 1 || r.Checkpoint.Functional.Infra != 1 || !r.Checkpoint.Data.Verified || r.Checkpoint.Data.Passed || !r.Checkpoint.Runtime.Checked || r.Checkpoint.Runtime.Passed {
		t.Fatal(string(b), e)
	}
	for _, raw := range []string{`{"fault_work_checkpoint":null}`, `{"fault_work_checkpoint":"SECRET"}`, `{"fault_work_checkpoint":{"data":{"tables_checked":9},"runtime":"SECRET","verdict":"SECRET"}}`} {
		b = safeResult(json.RawMessage(raw))
		if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), `"data"`) || strings.Contains(string(b), `"runtime"`) || strings.Contains(string(b), `"functional"`) {
			t.Fatal(string(b))
		}
	}
	b = safeResult(json.RawMessage(`{"fault_work_checkpoint":{"verified":false,"passed":false,"symptom_present":false}}`))
	if strings.Contains(string(b), `"functional"`) || strings.Contains(string(b), `"data"`) || strings.Contains(string(b), `"runtime"`) {
		t.Fatal("invented absent evidence", string(b))
	}
}

func TestLivenessProjectionKeepsOutcomeNotServiceNames(t *testing.T) {
	b := safeResult(json.RawMessage(`{"service_liveness":{"verified":true,"passed":false,"services_checked":2,"stopped":["PRIVATE"],"detail":"SECRET"}}`))
	if strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), "SECRET") || !strings.Contains(string(b), `"service_liveness"`) || !strings.Contains(string(b), `"services_checked":2`) {
		t.Fatal(string(b))
	}
	for _, raw := range []string{`{"service_liveness":null}`, `{"service_liveness":{"services_checked":5}}`, `{"service_liveness":"SECRET"}`} {
		b = safeResult(json.RawMessage(raw))
		if strings.Contains(string(b), `"service_liveness"`) {
			t.Fatal(string(b))
		}
	}
}

func TestReadinessProjectionWithholdsIdentities(t *testing.T) {
	b := safeResult(json.RawMessage(`{"service_readiness":{"verified":true,"passed":false,"services_checked":2,"unready":["PRIVATE"],"detail":"SECRET"}}`))
	if strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), "SECRET") || !strings.Contains(string(b), `"service_readiness"`) || !strings.Contains(string(b), `"services_checked":2`) {
		t.Fatal(string(b))
	}
}

func TestDuringWorkloadProjectionWithholdsChecksAndRows(t *testing.T) {
	b := safeResult(json.RawMessage(`{"during_workload":{"verified":true,"samples":4,"requests":4,"failed":2,"stopped":true,"budget_exhausted":false,"rows":[{"PRIVATE":"SECRET"}],"detail":"SECRET"}}`))
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "PRIVATE") || !strings.Contains(string(b), `"failed":2`) {
		t.Fatal(string(b))
	}
}

func TestSourceRepairProjectionWithholdsSourceAndImage(t *testing.T) {
	raw := json.RawMessage(`{"source_repair":{"configured":true,"snapshot":true,"builds":2,"deployments":2,"last_deployment_confirmed":true,"evidence_failed":false,"source":"PRIVATE","image":"SECRET","path":"SECRET"}}`)
	b := safeResult(raw)
	if !strings.Contains(string(b), `"source_repair"`) || strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), "SECRET") {
		t.Fatal(string(b))
	}
	b = safeResult(json.RawMessage(`{"source_repair":{"builds":99,"deployments":0}}`))
	if strings.Contains(string(b), "source_repair") {
		t.Fatal("unbounded summary", string(b))
	}
}

func TestSafeStabilitySummaryDoesNotDiscloseRows(t *testing.T) {
	raw := json.RawMessage(`{"stability":{"planned":3,"samples":2,"verified":true,"passed":false,"rows":[{"secret":"PRIVATE"}],"elapsed":"SECRET"}}`)
	b := safeResult(raw)
	if !strings.Contains(string(b), `"stability"`) || strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "rows") {
		t.Fatal(string(b))
	}
	if strings.Contains(string(safeResult(json.RawMessage(`{"stability":{"planned":100,"samples":2}}`))), "stability") {
		t.Fatal("invalid stability counts exported")
	}
}

func TestFaultOnlyScopePublicProjection(t *testing.T) {
	raw := json.RawMessage(`{"fault_data_verification":{"verified":false,"passed":false,"reason":"PRIVATE","fault_scope":{"verified":true,"passed":true,"tables_checked":1,"temporarily_unobserved":1,"table":"SECRET"}},"data_verification":{"verified":true,"passed":true,"fault_scope":{"verified":true,"passed":true,"tables_checked":1,"temporarily_unobserved":1}}}`)
	out := safeResult(raw)
	text := string(out)
	if strings.Contains(text, "SECRET") || strings.Contains(text, "PRIVATE") || strings.Contains(text, `"data_verification"`) || !strings.Contains(text, `"temporarily_unobserved":1`) {
		t.Fatal(text)
	}
}

func TestFreshWorkProjectionWithholdsPrivateValues(t *testing.T) {
	out := safeResult(json.RawMessage(`{"fresh_work":{"planned":2,"acknowledged":2,"verified":true,"passed":true,"fixture_sha256":"SECRET","events":[{"state":"intent","request_sha256":"PRIVATE"}]}}`))
	if strings.Contains(string(out), "SECRET") || strings.Contains(string(out), "PRIVATE") || !strings.Contains(string(out), `"fresh_work"`) {
		t.Fatal(string(out))
	}
}
