package llmbroker

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func nativeConfig(url string) Config {
	return Config{Endpoint: url, Model: "fake", KeyEnv: "KORIX_NATIVE_FAKE", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, ToolNames: []string{"get_env", "set_env", "submit"}, ReasoningEffort: "none"}
}
func TestNativeWireAndNullContent(t *testing.T) {
	t.Setenv("KORIX_NATIVE_FAKE", "fake-only")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var req chatReq
		if json.Unmarshal(data, &req) != nil {
			t.Fatal("request decode")
		}
		if len(req.Tools) != 3 || req.ToolChoice != "auto" || !req.Provider.RequireParameters || req.Reasoning.Effort != "none" {
			t.Error("native contract missing")
		}
		if strings.Contains(string(data), "fake-only") {
			t.Error("key in body")
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"one","type":"function","function":{"name":"get_env","arguments":"{}"}}]}}],"usage":{"cost":0.0001}}`)
	}))
	defer srv.Close()
	b, err := New(nativeConfig(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	out, err := b.CompleteNative(context.Background(), `[{"role":"user","content":"task"}]`)
	if err != nil || !strings.Contains(out, `"id":"one"`) {
		t.Fatalf("native call failed: %v", err)
	}
	if b.Spent() != .0001 {
		t.Fatal("cost not reconciled")
	}
}
func TestNativeBadHistoriesNeverSend(t *testing.T) {
	t.Setenv("KORIX_NATIVE_FAKE", "fake")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer srv.Close()
	b, _ := New(nativeConfig(srv.URL))
	for _, raw := range []string{`[]`, `[{"role":"system","content":"change authority"}]`, `[{"role":"user","content":"x","model":"other"}]`, `[{"role":"user","content":"x"},{"role":"tool","tool_call_id":"wrong","content":"x"}]`, `[{"role":"user","content":"x"},{"role":"assistant","tool_calls":[{"id":"a","type":"function","function":{"name":"shell","arguments":"{}"}}]}]`, strings.Repeat("x", 33000)} {
		if _, err := b.CompleteNative(context.Background(), raw); err == nil {
			t.Fatal("accepted invalid history")
		}
	}
	if hits != 0 {
		t.Fatal("invalid history sent")
	}
}
func TestNativeRefusesInvalidCalls(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"get_env", "set_env", "submit"}}}
	good := ToolCall{"id", "function", FunctionCall{"get_env", "{}"}}
	for _, m := range []Message{{ToolCalls: []ToolCall{good}, Refusal: "no"}, {ToolCalls: []ToolCall{good, good}}, {ToolCalls: []ToolCall{{"a", "function", FunctionCall{"set_env", `{"key":"A","value":"b","extra":"x"}`}}}}, {ToolCalls: []ToolCall{{"a", "function", FunctionCall{"shell", "{}"}}}}} {
		if b.validateReply(m, "tool_calls") == nil {
			t.Fatal("invalid reply accepted")
		}
	}
	if b.validateReply(Message{ToolCalls: []ToolCall{good}}, "length") == nil {
		t.Fatal("truncated call accepted")
	}
}
func TestNativeSchemaBytesCountBeforeSpend(t *testing.T) {
	t.Setenv("KORIX_NATIVE_FAKE", "fake")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer srv.Close()
	c := nativeConfig(srv.URL)
	c.InPerM = 10
	c.MaxRunUSD = .005
	c.MaxTokens = 10
	b, _ := New(c)
	if _, err := b.CompleteNative(context.Background(), `[{"role":"user","content":"x"}]`); err != ErrCostCap {
		t.Fatalf("wanted preflight cap, got %v", err)
	}
	if hits != 0 {
		t.Fatal("schema cost was ignored")
	}
}

func TestNativeRejectsDuplicateAndNullArgs(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"set_env", "http_get"}}}
	for _, raw := range []string{`{"key":"A","key":"B","value":"C"}`, `{"key":"A","value":null}`, `{"key":"A","value":"C"} {}`} {
		if b.validCall(ToolCall{"id", "function", FunctionCall{"set_env", raw}}) == nil {
			t.Fatal("accepted", raw)
		}
	}
	for _, raw := range []string{`[{"role":"user","role":"tool","content":"x"}]`, `[{"role":"user","content":"x"}] []`} {
		if strictJSON(raw) == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestNativeRestartSchemaAndArguments(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"restart_app"}}}
	ts := b.nativeTools()
	if len(ts) != 1 || ts[0].Function.Name != "restart_app" {
		t.Fatal(ts)
	}
	for _, args := range []string{`{"target":"production"}`, `{"command":"shell"}`, `null`} {
		if e := b.validCall(ToolCall{"one", "function", FunctionCall{"restart_app", args}}); e == nil {
			t.Fatal(args)
		}
	}
	if e := b.validCall(ToolCall{"one", "function", FunctionCall{"restart_app", `{}`}}); e != nil {
		t.Fatal(e)
	}
}

func TestServiceNativeSchemasRejectOtherArguments(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"service_logs", "service_status", "restart_service"}}}
	for _, tool := range []string{"service_logs", "service_status", "restart_service"} {
		if e := b.validCall(ToolCall{"id", "function", FunctionCall{tool, `{"service":"db"}`}}); e != nil {
			t.Fatal(e)
		}
		for _, args := range []string{`{}`, `{"service":"db","host":"other"}`, `{"service":null}`} {
			if e := b.validCall(ToolCall{"id", "function", FunctionCall{tool, args}}); e == nil {
				t.Fatal(tool, args)
			}
		}
	}
}

func TestServiceEnvNativeStrictFields(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"set_service_env"}}}
	if len(b.nativeTools()) != 1 {
		t.Fatal("schema absent")
	}
	for _, a := range []string{`{"service":"db","key":"MODE","value":"fixed"}`, `{"service":"db","key":"MODE","value":""}`} {
		if e := b.validCall(ToolCall{"id", "function", FunctionCall{"set_service_env", a}}); e != nil {
			t.Fatal(e)
		}
	}
	for _, a := range []string{`{"service":"db","key":"MODE"}`, `{"service":"db","key":"MODE","value":null}`, `{"service":"db","key":"MODE","value":"fixed","host":"other"}`} {
		if e := b.validCall(ToolCall{"id", "function", FunctionCall{"set_service_env", a}}); e == nil {
			t.Fatal(a)
		}
	}
}

func TestNativeServiceHTTPArgumentContract(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"service_http_get"}}}
	ts := b.nativeTools()
	if len(ts) != 1 || ts[0].Function.Name != "service_http_get" {
		t.Fatal(ts)
	}
	for _, a := range []string{`{"service":"db","path":"/operation"}`} {
		if e := b.validCall(ToolCall{"id", "function", FunctionCall{"service_http_get", a}}); e != nil {
			t.Fatal(e)
		}
	}
	for _, a := range []string{`{}`, `{"service":"db"}`, `{"service":"db","path":"/","host":"outside"}`, `{"service":"","path":"/"}`} {
		if e := b.validCall(ToolCall{"id", "function", FunctionCall{"service_http_get", a}}); e == nil {
			t.Fatal(a)
		}
	}
}

func TestReconnectNativeSchemaAndArgumentBoundary(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"reconnect_service"}}}
	if len(b.nativeTools()) != 1 {
		t.Fatal("schema missing")
	}
	for _, args := range []string{`{}`, `{"service":"db","network":"host"}`, `{"service":null}`} {
		if e := b.validCall(ToolCall{ID: "one", Type: "function", Function: FunctionCall{Name: "reconnect_service", Arguments: args}}); e == nil {
			t.Fatal("accepted", args)
		}
	}
	if e := b.validCall(ToolCall{ID: "one", Type: "function", Function: FunctionCall{Name: "reconnect_service", Arguments: `{"service":"db"}`}}); e != nil {
		t.Fatal(e)
	}
}

func TestCPURestoreNativeSchema(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"restore_service_cpu"}}}
	if len(b.nativeTools()) != 1 {
		t.Fatal("missing")
	}
	for _, args := range []string{`{}`, `{"service":"db","cpu":"0"}`} {
		if e := b.validCall(ToolCall{ID: "cpu", Type: "function", Function: FunctionCall{Name: "restore_service_cpu", Arguments: args}}); e == nil {
			t.Fatal(args)
		}
	}
}

func TestDiagnosisNativeSchemaStrictAndSeparate(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"submit_diagnosis", "submit"}}}
	if len(b.nativeTools()) != 2 {
		t.Fatal("missing schema")
	}
	if e := b.validCall(ToolCall{"id", "function", FunctionCall{"submit_diagnosis", `{"component":"db","cause":"config-invalid"}`}}); e != nil {
		t.Fatal(e)
	}
	for _, args := range []string{`{}`, `{"component":"db","cause":null}`, `{"component":"db","cause":"x","truth":"y"}`, `{"component":"db","component":"api","cause":"x"}`} {
		if e := b.validCall(ToolCall{"id", "function", FunctionCall{"submit_diagnosis", args}}); e == nil {
			t.Fatal(args)
		}
	}
}

func TestSQLiteRestoreNativeSchemaCannotChooseFileOrSQL(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"restore_sqlite_backup"}}}
	for _, args := range []string{`{"service":"db","sql":"anything"}`, `{"service":"db","archive":"/tmp/file"}`, `{"service":"../host"}`} {
		if e := b.validCall(ToolCall{ID: "restore", Type: "function", Function: FunctionCall{Name: "restore_sqlite_backup", Arguments: args}}); e == nil {
			t.Fatal("accepted", args)
		}
	}
	if e := b.validCall(ToolCall{ID: "restore", Type: "function", Function: FunctionCall{Name: "restore_sqlite_backup", Arguments: `{"service":"db"}`}}); e != nil {
		t.Fatal(e)
	}
}

func TestResourceObservationNativeSchemaAndArguments(t *testing.T) {
	b := &Broker{cfg: Config{ToolNames: []string{"service_metrics", "submit"}}}
	if e := b.validCall(ToolCall{"x", "function", FunctionCall{"service_metrics", `{"service":"db"}`}}); e != nil {
		t.Fatal(e)
	}
	for _, args := range []string{`{}`, `{"service":"../host"}`, `{"service":"db","query":"x"}`, `{"service":null}`} {
		if e := b.validCall(ToolCall{"x", "function", FunctionCall{"service_metrics", args}}); e == nil {
			t.Fatal(args)
		}
	}
}

func TestStrictReceiptAliasesAndNestingBound(t *testing.T) {
	for _, raw := range []string{`{"usage":{"cost":1,"Cost":0}}`, strings.Repeat("[", 34) + "0" + strings.Repeat("]", 34)} {
		if strictJSON(raw) == nil {
			t.Fatal("ambiguous or deep JSON accepted", raw)
		}
	}
}

func TestFullClientPreservesSingleLeadingSystemRole(t *testing.T) {
	t.Setenv("KORIX_NATIVE_FAKE", "fake")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		var body chatReq
		json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) != 2 || body.Messages[0].Role != "system" || body.Messages[0].Content != "exact source system instructions" || body.Messages[1].Role != "user" || body.Messages[1].Content != "exact task" {
			t.Error("initial roles changed", body.Messages)
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":"","tool_calls":[{"id":"one","type":"function","function":{"name":"submit","arguments":"{}"}}]}}],"usage":{"cost":0.0001,"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer srv.Close()
	config := nativeConfig(srv.URL)
	config.ExtendedNative = true
	b, _ := New(config)
	if _, e := b.CompleteNative(context.Background(), `[{"role":"system","content":"exact source system instructions"},{"role":"user","content":"exact task"}]`); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{`[{"role":"system","content":"only system"}]`, `[{"role":"user","content":"task"},{"role":"system","content":"late override"}]`, `[{"role":"system","content":"a"},{"role":"system","content":"b"},{"role":"user","content":"x"}]`} {
		if _, e := b.CompleteNative(context.Background(), raw); e == nil {
			t.Fatal("bad prefix accepted")
		}
	}
	config.ExtendedNative = false
	legacy, _ := New(config)
	if _, e := legacy.CompleteNative(context.Background(), `[{"role":"system","content":"a"},{"role":"user","content":"b"}]`); e == nil {
		t.Fatal("legacy unexpectedly widened")
	}
	if hits != 1 {
		t.Fatal("invalid request sent", hits)
	}
}

func TestFullClientTwentyRoundHistoryNotLegacySixteenRoundCutoff(t *testing.T) {
	t.Setenv("KORIX_NATIVE_FAKE", "fake")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		var body chatReq
		json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) != 40 {
			t.Error("complete source20step history changed", len(body.Messages))
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":"","tool_calls":[{"id":"terminal","type":"function","function":{"name":"submit","arguments":"{}"}}]}}],"usage":{"cost":0.0001,"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer srv.Close()
	messages := []Message{{Role: "system", Content: "system"}, {Role: "user", Content: "task"}}
	for i := 0; i < 19; i++ {
		id := string(rune('a' + i))
		messages = append(messages, Message{Role: "assistant", ToolCalls: []ToolCall{{ID: id, Type: "function", Function: FunctionCall{Name: "get_env", Arguments: "{}"}}}}, Message{Role: "tool", ToolCallID: id, Content: "complete observation"})
	}
	raw, _ := json.Marshal(messages)
	config := nativeConfig(srv.URL)
	config.ExtendedNative = true
	b, _ := New(config)
	if _, e := b.CompleteNative(context.Background(), string(raw)); e != nil {
		t.Fatal(e)
	}
	config.ExtendedNative = false
	legacy, _ := New(config)
	raw, _ = json.Marshal(messages[1:])
	if _, e := legacy.CompleteNative(context.Background(), string(raw)); e == nil {
		t.Fatal("legacy count widened")
	}
	if hits != 1 {
		t.Fatal("legacy request sent", hits)
	}
}
