package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

type mcpEnv struct{ value string }

func (f *mcpEnv) Env(context.Context) (map[string]string, error) {
	return map[string]string{"MODE": f.value}, nil
}
func (f *mcpEnv) SetEnv(_ context.Context, _ string, v string) (string, error) {
	f.value = v
	return "recreated", nil
}

// Real Python client/MCP/supervisor processes reach the actual Go gateway and
// shared ledger. No Docker, vendor client or model is involved in this test.
func TestActualMCPSupervisorCallsGoGatewayAndSharedBudget(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	for _, steps := range []int{10, 1} {
		t.Run(strconv.Itoa(steps), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			dir := t.TempDir()
			names := []string{"get_env", "set_env", "submit"}
			tools, err := llmbroker.MCPTools(names)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(tools)
			catalog := filepath.Join(dir, "tools.json")
			os.WriteFile(catalog, raw, 0600)
			script := filepath.Join(dir, "client.py")
			source := `import json,os,subprocess,sys
p=subprocess.Popen([sys.executable,'-m','korix_adapter','--socket',os.environ['KORIX_CONTROLLER_SOCKET'],'--catalog',sys.argv[1]],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
messages=[{'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}},{'jsonrpc':'2.0','method':'notifications/initialized'}]
for ident,name,args in [(2,'get_env',{}),(3,'set_env',{'key':'MODE','value':'fixed'}),(4,'submit',{})]:
 messages.append({'jsonrpc':'2.0','id':ident,'method':'tools/call','params':{'name':name,'arguments':args}})
out,err=p.communicate(''.join(json.dumps(x)+'\n' for x in messages),timeout=5)
assert p.returncode==0,err
rows=[json.loads(x) for x in out.splitlines()]
assert len(rows)==4,rows
assert not rows[1]['result']['isError'],rows
expected=sys.argv[2]=='limited'
assert rows[2]['result']['isError']==expected,rows
assert rows[3]['result']['isError']==expected,rows
`
			os.WriteFile(script, []byte(source), 0600)
			mode := "full"
			if steps == 1 {
				mode = "limited"
			}
			cmd := exec.CommandContext(ctx, "python3", "-m", "korix_adapter.supervisor", "--timeout", "7", "--", "python3", script, catalog, mode)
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
			policy, err := gateway.NewPolicy(names, nil, gateway.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			ledger, err := experiment.OpenLedger(experiment.Budget{MaxUSD: .05, MaxCalls: 1, MaxTokens: 100, MaxSteps: steps, MaxSeconds: 30}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			app := &mcpEnv{value: "broken"}
			server := &gateway.Server{Policy: policy, Exec: app, VisibleEnv: map[string]bool{"MODE": true}, Ledger: ledger}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
			if err = cmd.Wait(); err != nil {
				t.Fatal(err, stderr.String())
			}
			if err = <-done; err != nil && !strings.Contains(err.Error(), "file already closed") {
				t.Fatal(err)
			}
			if steps == 1 {
				if app.value != "broken" || server.Submitted() {
					t.Fatal("budget bypass")
				}
			} else if app.value != "fixed" || !server.Submitted() {
				t.Fatal("MCP repair did not complete")
			}
		})
	}
}
