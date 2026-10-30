package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

// Actual local HTTP client -> Python bridge/supervisor -> Go gateway/broker ->
// fake HTTP provider, sharing the durable allowance. No paid API or Docker.
func TestChatBridgeUsesRealBrokerAndAggregateAllowance(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	var hits atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "Bearer fake-controller-only" {
			t.Error("missing fixed controller credential")
		}
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		json.Unmarshal(raw, &req)
		if req["model"] != "fake-fixed-model" {
			t.Error("client altered model")
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"one","type":"function","function":{"name":"get_env","arguments":"{}"}}]}}],"usage":{"cost":0.0001,"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer provider.Close()
	broker, err := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "KORIX_FAKE_KEY", Endpoint: provider.URL, Model: "fake-fixed-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 100, ToolNames: []string{"get_env"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	budget, err := experiment.OpenPersistedLedger("chat-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 10000, MaxSteps: 20, MaxSeconds: 30}, time.Now(), filepath.Join(dir, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	broker.SetExperimentLedger(budget, "attempt-1")
	tools, err := llmbroker.MCPTools([]string{"get_env"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(tools)
	catalog := filepath.Join(dir, "tools.json")
	os.WriteFile(catalog, raw, 0600)
	script := filepath.Join(dir, "client.py")
	source := `import json,os,sys,urllib.request,urllib.error
catalog=json.load(open(sys.argv[1]))
request={'model':os.environ['KORIX_CHAT_MODEL'],'messages':[{'role':'user','content':'repair'}],'tools':[{'type':'function','function':{'name':t['name'],'description':t['description'],'parameters':t['inputSchema']}} for t in catalog]}
url=os.environ['KORIX_CHAT_BASE_URL']+'/chat/completions'
# Unsupported settings refuse locally without consuming provider allowance.
bad=dict(request);bad['model']='route-elsewhere'
try:urllib.request.urlopen(urllib.request.Request(url,data=json.dumps(bad).encode(),headers={'Content-Type':'application/json'}),timeout=3);raise AssertionError('bad route accepted')
except urllib.error.HTTPError as e:assert e.code==400
with urllib.request.urlopen(urllib.request.Request(url,data=json.dumps(request).encode(),headers={'Content-Type':'application/json'}),timeout=3) as response:result=json.load(response)
assert result['choices'][0]['message']['role']=='assistant',result
assert result['choices'][0]['message']['tool_calls'][0]['function']['name']=='get_env',result
assert 'usage' not in result
try:urllib.request.urlopen(urllib.request.Request(url,data=json.dumps(request).encode(),headers={'Content-Type':'application/json'}),timeout=3);raise AssertionError('aggregate call cap bypassed')
except urllib.error.HTTPError as e:assert e.code==502
`
	os.WriteFile(script, []byte(source), 0600)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-m", "korix_adapter.supervisor", "--timeout", "7", "--chat-catalog", catalog, "--", "python3", script, catalog)
	cmd.Dir = filepath.Join("..", "..", "agents")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	policy, err := gateway.NewPolicy([]string{"llm"}, nil, gateway.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	server := &gateway.Server{Policy: policy, Broker: broker, Ledger: budget}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
	if err = cmd.Wait(); err != nil {
		t.Fatal(err, stderr.String())
	}
	<-done
	if hits.Load() != 1 || budget.Remaining().MaxCalls != 0 {
		t.Fatal("provider/budget mismatch", hits.Load(), budget.Remaining())
	}
}
