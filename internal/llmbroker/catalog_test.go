package llmbroker

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPCatalogSharesNativeSchemasAndHidesModelTransport(t *testing.T) {
	names := []string{"llm", "get_env", "set_env", "submit_diagnosis", "service_metrics", "read_source", "submit"}
	got, err := MCPTools(names)
	if err != nil || len(got) != len(names)-1 {
		t.Fatal(got, err)
	}
	native := (&Broker{cfg: Config{ToolNames: names}}).nativeTools()
	for i, tool := range got {
		want, _ := json.Marshal(native[i].Function.Parameters)
		actual, _ := json.Marshal(tool.InputSchema)
		if string(want) != string(actual) || tool.Name != native[i].Function.Name {
			t.Fatal("schema drift", tool.Name)
		}
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{"endpoint", "api_key", "reference_diagnosis", "fixture_sha256"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("private field", secret)
		}
	}
}
func TestMCPCatalogRefusesUnsupportedAndDuplicateNames(t *testing.T) {
	for _, names := range [][]string{{"shell"}, {"read_file"}, {"reset"}, {"get_env", "get_env"}, {"evaluator"}} {
		if _, err := MCPTools(names); err == nil {
			t.Fatal("unimplemented catalog", names)
		}
	}
}

func TestSingleAppLogsSchemaHasNoSelectors(t *testing.T) {
	catalog, err := MCPTools([]string{"logs"})
	if err != nil || len(catalog) != 1 {
		t.Fatal(catalog, err)
	}
	props := catalog[0].InputSchema["properties"].(map[string]any)
	if len(props) != 0 || catalog[0].InputSchema["additionalProperties"] != false {
		t.Fatal(catalog)
	}
	b := &Broker{cfg: Config{ToolNames: []string{"logs"}}}
	if err = b.validCall(ToolCall{ID: "log-call", Type: "function", Function: FunctionCall{Name: "logs", Arguments: `{"service":"other"}`}}); err == nil {
		t.Fatal("selector accepted")
	}
}
func TestSingleAppStatusNativeContract(t *testing.T) {
	catalog, err := MCPTools([]string{"app_status"})
	if err != nil || len(catalog) != 1 {
		t.Fatal(catalog, err)
	}
	b := &Broker{cfg: Config{ToolNames: []string{"app_status"}}}
	if err = b.validCall(ToolCall{ID: "status-call", Type: "function", Function: FunctionCall{Name: "app_status", Arguments: `{"host":"elsewhere"}`}}); err == nil {
		t.Fatal("selector accepted")
	}
	if err = b.validCall(ToolCall{ID: "status-call", Type: "function", Function: FunctionCall{Name: "app_status", Arguments: `{}`}}); err != nil {
		t.Fatal(err)
	}
}

func TestAppMetricsCatalogNoSelectorContract(t *testing.T) {
	tools, e := MCPTools([]string{"app_metrics"})
	if e != nil || len(tools) != 1 {
		t.Fatal(tools, e)
	}
	b := &Broker{cfg: Config{ToolNames: []string{"app_metrics"}}}
	if e = b.validCall(ToolCall{"x", "function", FunctionCall{"app_metrics", `{}`}}); e != nil {
		t.Fatal(e)
	}
	if e = b.validCall(ToolCall{"x", "function", FunctionCall{"app_metrics", `{"service":"other"}`}}); e == nil {
		t.Fatal("selector accepted")
	}
}
