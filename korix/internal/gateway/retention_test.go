package gateway

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRetentionCredentialShapes(t *testing.T) {
	for _, s := range []string{
		`{"Authorization":"Bearer fake-provider-credential","Cookie":"fake-session","api_key":"fake-key","task":"preserve this"}`,
		`Authorization: Bearer fake-provider-credential`,
		`password=shortpass https://user:shortpass@example.invalid`,
		`{"messages":[{"role":"tool","content":"{\"password\":\"shortpass\",\"ok\":true}"}]}`,
		`{"tool_calls":[{"function":{"arguments":"{\"token\":\"fake-key\"}"}}]}`,
	} {
		got := RetentionText(s)
		for _, bad := range []string{"fake-provider-credential", "fake-session", "fake-key", "shortpass"} {
			if strings.Contains(got, bad) {
				t.Fatalf("retained %s in %s", bad, got)
			}
		}
	}
	if got := RetentionText(`{"answer":"app is running","records":[{"id":1,"title":"hello"}]}`); !strings.Contains(got, "hello") || !strings.Contains(got, "app is running") {
		t.Fatal(got)
	}
}
func TestRetainedTraceNeverPersistsEnvValuesOrMutatesInput(t *testing.T) {
	req := Request{Tool: ToolSetEnv, Args: map[string]string{"key": "CONFIG", "value": "shortbaresecret"}}
	row := RetainedTrace(TraceEvent{Tool: ToolSetEnv, Request: &req})
	if row.Request.Args["value"] != "<withheld>" || req.Args["value"] != "shortbaresecret" {
		t.Fatal(row, req)
	}
	response := Response{OK: true, Output: "PASSWORD=shortbaresecret\nNORMAL=visible"}
	row = RetainedTrace(TraceEvent{Tool: ToolGetEnv, Response: &response})
	b, _ := json.Marshal(row)
	if strings.Contains(string(b), "shortbaresecret") || strings.Contains(string(b), "NORMAL") || response.Output == row.Response.Output {
		t.Fatal(string(b))
	}
}
func TestRetentionBoundAndResidualFreeText(t *testing.T) {
	// Arbitrary unlabeled free text cannot be recognized as a credential.
	if RetentionText("ordinary unlabeled shortbaresecret") != "ordinary unlabeled shortbaresecret" {
		t.Fatal("unexpected opaque stripping")
	}
	v := `{"password":"shortpass"}`
	for i := 0; i < 20; i++ {
		b, _ := json.Marshal(map[string]string{"content": v})
		v = string(b)
	}
	if strings.Contains(RetentionText(v), "shortpass") {
		t.Fatal("nesting bound failed")
	}
}

func TestNativeHistoryEnvRetention(t *testing.T) {
	raw := `[{"role":"assistant","tool_calls":[{"id":"env1","function":{"name":"get_env","arguments":"{}"}}]},{"role":"tool","tool_call_id":"env1","content":"NORMAL=shortbaresecret"},{"role":"assistant","tool_calls":[{"id":"set1","function":{"name":"set_env","arguments":"{\"key\":\"NORMAL\",\"value\":\"shortbaresecret\"}"}}]}]`
	got := RetentionText(raw)
	if strings.Contains(got, "shortbaresecret") || !strings.Contains(got, "env1") || !strings.Contains(got, "set1") {
		t.Fatal(got)
	}
}

func TestRetentionPreservesExactNumbers(t *testing.T) {
	if got := RetentionText(`{"id":9007199254740993}`); !strings.Contains(got, "9007199254740993") {
		t.Fatal(got)
	}
}
