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
