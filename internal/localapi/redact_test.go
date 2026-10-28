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
