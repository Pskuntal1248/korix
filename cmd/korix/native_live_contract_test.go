package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type nativeLiveCall struct{ Name, Arguments string }

// Pure fixture plan. It cannot contact Docker, a provider or credentials.
func nativeLiveScript(multiservice, process, dependency, config, nativePort, isolation, cpu, fileConfig, recoveryMode, replayMode, diagnosisMode, missingConfig bool) (calls []nativeLiveCall) {
	names := []string{"http_get", "get_env", "set_env", "http_get", "submit"}
	if process {
		names = []string{"http_get", "http_get", "restart_app", "http_get", "submit"}
	}
	if dependency {
		names = []string{"http_get", "service_status", "restart_service", "http_get", "submit"}
	}
	if config {
		names = []string{"http_get", "service_http_get", "set_service_env", "service_http_get", "submit"}
	}
	if nativePort || isolation || cpu {
		names = []string{"http_get", "service_status", "set_service_env", "http_get", "submit"}
	}
	if recoveryMode {
		names[2] = "restore_sqlite_backup"
	}
	if fileConfig && !recoveryMode {
		names[2] = "set_service_config"
	}
	if cpu {
		names[2] = "restore_service_cpu"
	}
	if isolation {
		names[2] = "reconnect_service"
	}
	if replayMode {
		names = []string{"http_get", "service_status", "restore_sqlite_backup", "replay_acknowledged_work", "http_get", "submit"}
	}
	if diagnosisMode {
		names = append(names[:4], "submit_diagnosis", "submit")
	}
	for hits, name := range names {
		args := "{}"
		if hits == 0 || hits == 3 || (process && hits == 1) {
			path := "/"
			if multiservice {
				path = "/records"
			}
			args = fmt.Sprintf(`{"path":%q}`, path)
		}
		if hits == 2 && !process && !dependency {
			args = `{"key":"APP_MODE","value":"ok"}`
		}
		if dependency && (hits == 1 || hits == 2) {
			args = `{"service":"db"}`
		}
		if config && (hits == 1 || hits == 3) {
			args = `{"service":"db","path":"/records"}`
		}
		if (nativePort || isolation || cpu) && hits == 1 {
			args = `{"service":"db"}`
		}
		if (config || nativePort) && hits == 2 {
			args = `{"service":"db","key":"RECORDS_MODE","value":"ok"}`
		}
		if (isolation || cpu) && hits == 2 {
			args = `{"service":"db"}`
		}
		if replayMode && (hits == 3 || hits == 4) {
			if hits == 3 {
				args = `{"service":"db"}`
			} else {
				args = `{"path":"/records"}`
			}
		}
		if recoveryMode && hits == 2 {
			args = `{"service":"db"}`
		}
		if diagnosisMode && hits == 4 {
			args = `{"component":"db","cause":"json-config-value-invalid"}`
			if missingConfig {
				args = `{"component":"db","cause":"json-config-key-missing"}`
			}
		}
		calls = append(calls, nativeLiveCall{name, args})
	}
	if diagnosisMode {
		calls = []nativeLiveCall{calls[0], calls[1], calls[4], calls[2], calls[3], calls[5]}
	}
	return calls
}

// Only the local-scripted-provider test fixture receives this explicit token
// ceiling. It neither edits owner scenarios nor changes dollar/call approvals.
func nativeLiveTestInput(data []byte) ([]byte, error) {
	var s scenario.Scenario
	if err := yaml.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.Agent == nil || s.Agent.LLM == nil {
		return nil, errors.New("native fixture requires model configuration")
	}
	s.Agent.LLM.MaxTokens = 512
	s.Agent.LLM.MaxTotalTokens = 200000
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return yaml.Marshal(&s)
}

func TestNativeLiveFixtureDiagnosisOrderingAndTokenBudget(t *testing.T) {
	for _, name := range []string{"diagnosis", "missing-config", "json-incident", "replay", "recovery", "ack-work", "file-config", "native-port", "dependency-config", "network-isolation", "cpu-quota", "composite", "process", "dependency", "seed"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "test", "multiservice", name+"-scenario.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		input, e := nativeLiveTestInput(data)
		if e != nil {
			t.Fatalf("%s: %v", name, e)
		}
		var original, prepared scenario.Scenario
		if yaml.Unmarshal(data, &original) != nil || yaml.Unmarshal(input, &prepared) != nil {
			t.Fatal("decode")
		}
		if prepared.Agent.LLM.MaxTotalTokens != 200000 || prepared.Agent.LLM.MaxTokens != 512 || prepared.Agent.LLM.MaxCostUSD != original.Agent.LLM.MaxCostUSD || prepared.Agent.LLM.MaxCalls != original.Agent.LLM.MaxCalls {
			t.Fatal("test token fix changed financial/call scope", name)
		}
	}
	for _, missing := range []bool{false, true} {
		calls := nativeLiveScript(true, false, false, false, true, false, false, true, false, false, true, missing)
		names := []string{}
		for _, call := range calls {
			names = append(names, call.Name)
		}
		if strings.Join(names, ",") != "http_get,service_status,submit_diagnosis,set_service_config,http_get,submit" {
			t.Fatal(names)
		}
		var args map[string]string
		if json.Unmarshal([]byte(calls[2].Arguments), &args) != nil || args["component"] != "db" || args["cause"] != map[bool]string{false: "json-config-value-invalid", true: "json-config-key-missing"}[missing] {
			t.Fatal(calls[2])
		}
		if calls[3].Arguments != `{"service":"db","key":"RECORDS_MODE","value":"ok"}` || calls[4].Arguments != `{"path":"/records"}` {
			t.Fatal("call/result arguments shifted with diagnosis", calls)
		}
	}
}

type liveScriptExecutor struct{ diagnosed, changed bool }

func (*liveScriptExecutor) Env(context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}
func (*liveScriptExecutor) SetEnv(context.Context, string, string) (string, error) {
	return "", errors.New("unexpected single-app mutation")
}
func (e *liveScriptExecutor) SubmitDiagnosis(_ context.Context, component, cause string) error {
	if component != "db" || cause == "" || e.diagnosed {
		return errors.New("invalid or repeated diagnosis")
	}
	e.diagnosed = true
	return nil
}
func (e *liveScriptExecutor) SetServiceConfig(_ context.Context, service, key, value string) (string, error) {
	if !e.diagnosed {
		return "", errors.New("mutation preceded diagnosis")
	}
	if service != "db" || key != "RECORDS_MODE" || value != "ok" {
		return "", errors.New("wrong mutation")
	}
	e.changed = true
	return "accepted", nil
}
func (*liveScriptExecutor) ServiceStatus(context.Context, string) (string, error) {
	return `{"running":true,"status":"running"}`, nil
}
func (*liveScriptExecutor) HTTPGet(context.Context, string) (string, error) {
	return `{"status":200,"body":"fixture","truncated":false}`, nil
}

func TestNativeLiveFixtureScriptPassesActualDiagnosisGateway(t *testing.T) {
	for _, missing := range []bool{false, true} {
		tools := []string{"http_get", "service_status", "set_service_config", "submit_diagnosis", "submit"}
		policy, e := gateway.NewPolicy(tools, nil, gateway.Limits{})
		if e != nil {
			t.Fatal(e)
		}
		executor := &liveScriptExecutor{}
		server := &gateway.Server{Policy: policy, Exec: executor, AllowedServices: map[string]bool{"db": true}, ServiceConfigKeys: map[string]map[string]bool{"db": {"RECORDS_MODE": true}}, RequireDiagnosisBeforeMutation: true}
		for _, call := range nativeLiveScript(true, false, false, false, true, false, false, true, false, false, true, missing) {
			var args map[string]string
			if json.Unmarshal([]byte(call.Arguments), &args) != nil {
				t.Fatal(call)
			}
			if status, response := server.Do(context.Background(), gateway.Request{Tool: call.Name, Args: args}); status != 200 || !response.OK {
				t.Fatal("fixture violates actual gateway", call, status, response)
			}
		}
		if !executor.diagnosed || !executor.changed || !server.Submitted() {
			t.Fatal("fixture incomplete")
		}
	}
}

func (*liveScriptExecutor) RestartService(context.Context, string) (string, error) {
	return "", errors.New("unexpected restart")
}
