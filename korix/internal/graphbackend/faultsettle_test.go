package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestConfirmedConfigFaultCanBreakReadinessAndStillReachRepair(t *testing.T) {
	r, _ := fixture(t, model)
	var broken atomic.Bool
	dbValue := "seed-v1"
	apiRuns, dbRuns := 0, 0
	envValue := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			if broken.Load() {
				w.WriteHeader(503)
			}
			return
		}
		if r.URL.Path == "/records" && broken.Load() {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, dbValue)
	}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if args[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		if args[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if args[0] == "run" {
			name := ""
			mode := "ok"
			for i, v := range args {
				if v == "--name" {
					name = args[i+1]
				}
				if v == "-e" && strings.HasPrefix(args[i+1], "APP_MODE=") {
					mode = strings.TrimPrefix(args[i+1], "APP_MODE=")
				}
			}
			if strings.HasPrefix(name, "korix-app-") && strings.HasSuffix(name, "-api") {
				apiRuns++
				envValue = mode
				broken.Store(mode != "ok")
			}
			if strings.HasPrefix(name, "korix-app-") && strings.HasSuffix(name, "-db") {
				dbRuns++
			}
			return "", nil
		}
		if args[0] == "inspect" {
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "APP_MODE="+envValue), nil
		}
		return "", nil
	}
	yaml := `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: graph-integration}
mode: custom_fault
app:
  compose: {file: compose.yaml, service: api, port: 8080}
  health: {path: /health, within: 150ms}
faults:
  - {id: bad, type: config_failure, target: api, expect: [up], params: {source: env, key: APP_MODE, value: broken}}
agent: {runtime: command, entrypoint: agent, tools: [get_env, set_env, submit]}
checks:
  - {id: up, type: http, path: /records, bodyContains: seed-v1}
  - {id: data, type: http, path: /preserved, bodyContains: seed-v1}
preserve: [data]
limits: {setup: 3s, agent: 3s, grade: 3s, teardown: 3s}
`
	s, e := scenario.Parse(strings.NewReader(yaml))
	if e != nil {
		t.Fatal(e)
	}
	l, e := ledger.Open(filepath.Join(t.TempDir(), "ledger.jsonl"), "run-12345678")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	agentCalled := false
	result, e := runner.Run(context.Background(), s, b, repairAgent(func(c context.Context) error { agentCalled = true; _, e := b.SetEnv(c, "APP_MODE", "ok"); return e }), l)
	if e != nil || !result.Passed || !result.Scored || result.FaultManifested == nil || !*result.FaultManifested || result.Preservation == nil || !result.Preservation.Passed {
		t.Fatalf("result=%+v err=%v", result, e)
	}
	if !agentCalled {
		t.Fatal("confirmed readiness-breaking fault never reached agent")
	}
	if apiRuns != 3 || dbRuns != 1 {
		t.Fatalf("api runs=%d db runs=%d; dependency must not recreate during primary repair", apiRuns, dbRuns)
	}
}
