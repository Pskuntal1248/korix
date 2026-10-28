//go:build dockerlive

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runner"
)

// Real Docker + real native Python graph + local scripted provider. No external
// model, user key or paid requests. Must not be called a model-quality test.
func TestLiveNativeIncidentCLI(t *testing.T) {
	liveNative(t, false, false, false, false, false, false, false)
}
func TestLiveNativeMultiServiceCLI(t *testing.T) {
	liveNative(t, true, false, false, false, false, false, false)
}
func TestLiveNativeExplicitSeedCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, false, false)
}
func TestLiveNativeProcessDataPreservationCLI(t *testing.T) {
	liveNative(t, true, true, true, false, false, false, false)
}
func TestLiveNativeDependencyDataRecoveryCLI(t *testing.T) {
	liveNative(t, true, true, false, true, false, false, false)
}
func TestLiveNativeDependencyConfigRecoveryCLI(t *testing.T) {
	liveNative(t, true, true, false, false, true, false, false)
}
func TestLiveNativePortSQLiteRecoveryCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false)
}
func TestLiveNativeNetworkIsolationCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, false, true)
}
func TestLiveNativeCPUQuotaCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, false, false, true)
}
func TestLiveNativeCompositeIdentityCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, true)
}
func TestLiveNativeSQLiteReplayCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, false, true, true, false, false, false, true, true)
}
func TestLiveNativeSQLiteRecoveryCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, false, true, true, false, false, false, true)
}
func TestLiveNativeMissingConfigCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, false, true, true, false, true, true)
}
func TestLiveNativeDiagnosisCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, false, true, true, true, true)
}
func TestLiveNativeJSONIncidentCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, false, true, true, true)
}
func TestLiveNativeAcknowledgedWorkCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, false, true, true)
}
func TestLiveNativeFileConfigCLI(t *testing.T) {
	liveNative(t, true, true, false, false, false, true, false, false, false, true)
}
func liveNative(t *testing.T, multiservice, explicitSeed, process, dependency, config, nativePort, isolation bool, cpuMode ...bool) {
	cpu := len(cpuMode) >= 1 && cpuMode[0]
	composite := len(cpuMode) >= 2 && cpuMode[1]
	ackWork := len(cpuMode) >= 4 && cpuMode[3]
	jsonIncident := len(cpuMode) >= 5 && cpuMode[4]
	diagnosisMode := len(cpuMode) >= 6 && cpuMode[5]
	missingConfig := len(cpuMode) >= 7 && cpuMode[6]
	replayMode := len(cpuMode) >= 9 && cpuMode[8]
	recoveryMode := len(cpuMode) >= 8 && cpuMode[7]
	fileConfig := len(cpuMode) >= 3 && cpuMode[2]
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("Docker CLI required; test not verified")
	}
	if out, err := exec.Command("docker", "info").CombinedOutput(); err != nil {
		t.Fatalf("Docker daemon required: %v %s", err, out)
	}
	t.Setenv("KORIX_LIVE_FAKE_ONLY", "synthetic-not-a-provider-key")
	hits := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []llmbroker.Message `json:"messages"`
			Tools    []llmbroker.Tool    `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		wantTools := 4
		if process {
			wantTools = 3
		}
		if dependency {
			wantTools = 4
		}
		if config || nativePort || isolation || cpu {
			wantTools = 5
		}
		if replayMode {
			wantTools++
		}
		if diagnosisMode {
			wantTools++
		}
		if len(req.Tools) != wantTools {
			t.Error("native schemas missing")
		}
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
		if hits >= len(names) {
			t.Error("unexpected call")
			w.WriteHeader(400)
			return
		}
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
		msg := llmbroker.Message{Role: "assistant", ToolCalls: []llmbroker.ToolCall{{ID: string(rune('a' + hits)), Type: "function", Function: llmbroker.FunctionCall{Name: names[hits], Arguments: args}}}}
		hits++
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": msg}}, "usage": map[string]any{"cost": 0}})
	}))
	defer provider.Close()
	old := newBroker
	t.Cleanup(func() { newBroker = old })
	newBroker = func(c llmbroker.Config) (gateway.Broker, error) {
		c.Endpoint = provider.URL
		c.KeyFile = ""
		c.KeyEnv = "KORIX_LIVE_FAKE_ONLY"
		c.AllowLoopbackHTTP = true
		return llmbroker.New(c)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	fixture := "test/incident-library/scenario.yaml"
	if multiservice {
		fixture = "test/multiservice/scenario.yaml"
	}
	if explicitSeed {
		fixture = "test/multiservice/seed-scenario.yaml"
	}
	if process {
		fixture = "test/multiservice/process-scenario.yaml"
	}
	if dependency {
		fixture = "test/multiservice/dependency-scenario.yaml"
	}
	if config {
		fixture = "test/multiservice/dependency-config-scenario.yaml"
	}
	if nativePort {
		fixture = "test/multiservice/native-port-scenario.yaml"
	}
	if isolation {
		fixture = "test/multiservice/network-isolation-scenario.yaml"
	}
	if cpu {
		fixture = "test/multiservice/cpu-quota-scenario.yaml"
	}
	if composite {
		fixture = "test/multiservice/composite-scenario.yaml"
	}
	if fileConfig {
		fixture = "test/multiservice/file-config-scenario.yaml"
	}
	if ackWork {
		fixture = "test/multiservice/ack-work-scenario.yaml"
	}
	if jsonIncident {
		fixture = "test/multiservice/json-incident-scenario.yaml"
	}
	if diagnosisMode {
		fixture = "test/multiservice/diagnosis-scenario.yaml"
	}
	if recoveryMode {
		fixture = "test/multiservice/recovery-scenario.yaml"
	}
	if replayMode {
		fixture = "test/multiservice/replay-scenario.yaml"
	}
	if missingConfig {
		fixture = "test/multiservice/missing-config-scenario.yaml"
	}
	data, err := os.ReadFile(filepath.Join(root, fixture))
	if err != nil {
		t.Fatal(err)
	}
	// Max tokens larger for meaningful native JSON; endpoint is overridden above.
	input := strings.Replace(string(data), "maxTokens: 128", "maxTokens: 512", 1)
	dir := t.TempDir()
	scenarioPath := filepath.Join(dir, "scenario.yaml")
	os.WriteFile(scenarioPath, []byte(input), 0600)
	outDir := filepath.Join(root, "korix-results", fmt.Sprintf("native-live-%d", time.Now().UnixNano()))
	t.Logf("Evidence retained at %s", outDir)
	args := []string{"run", "--project", root, "--out", outDir}
	if multiservice {
		args = append(args, "--runtime-policy", filepath.Join(root, "test/multiservice/runtime-policy.json"))
	}
	args = append(args, scenarioPath)
	code, stdout, stderr := do(args...)
	if code != 0 {
		t.Fatalf("CLI exit%d\n%s\n%s", code, stdout, stderr)
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		Diagnosis              *diagnosis.Verdict         `json:"diagnosis"`
		AcknowledgedWork       *ackwork.Report            `json:"acknowledged_work"`
		RestartProbe           *runner.RestartProbeReport `json:"restart_probe"`
		Passed                 bool                       `json:"passed"`
		Scored                 bool                       `json:"scored"`
		FaultManifested        bool                       `json:"fault_manifested"`
		CleanupError           string                     `json:"cleanup_error"`
		RuntimeInvariants      *runner.RuntimeInvariants  `json:"runtime_invariants"`
		DataVerification       *dataseed.Verification     `json:"data_verification"`
		FaultDataVerification  *dataseed.Verification     `json:"fault_data_verification"`
		FaultRuntimeInvariants *runner.RuntimeInvariants  `json:"fault_runtime_invariants"`
	}
	if json.Unmarshal(raw, &res) != nil || !res.Passed || !res.Scored || !res.FaultManifested || res.CleanupError != "" {
		t.Fatalf("bad result: %s", raw)
	}
	if res.RuntimeInvariants == nil || !res.RuntimeInvariants.Checked || !res.RuntimeInvariants.Passed {
		t.Fatalf("runtime topology evidence absent: %s", raw)
	}
	images, e := os.ReadFile(filepath.Join(outDir, "runtime-images.json"))
	if e != nil {
		t.Fatal(e)
	}
	var imageEvidence struct {
		Images []dockercli.ImageIdentity `json:"images"`
	}
	if json.Unmarshal(images, &imageEvidence) != nil || len(imageEvidence.Images) < 2 {
		t.Fatal("app/agent actual image evidence missing")
	}
	for _, im := range imageEvidence.Images {
		if len(im.LocalID) != 71 || !strings.HasPrefix(im.LocalID, "sha256:") {
			t.Fatal("invalid actual image evidence", im)
		}
	}
	if explicitSeed && (res.DataVerification == nil || !res.DataVerification.Verified || !res.DataVerification.Passed || res.DataVerification.TablesChecked != func() int {
		if recoveryMode {
			return 2
		}
		return 1
	}()) {
		t.Fatalf("direct database oracle evidence missing: %s", raw)
	}
	if (config || nativePort || isolation || cpu) && (res.FaultDataVerification == nil || !res.FaultDataVerification.Passed || res.FaultRuntimeInvariants == nil || !res.FaultRuntimeInvariants.Passed) {
		t.Fatal("pre-agent evidence absent", string(raw))
	}
	if nativePort && (res.RestartProbe == nil || !res.RestartProbe.Verified || !res.RestartProbe.Passed || len(res.RestartProbe.Restarted) != 1) {
		t.Fatal("restart resistance evidence missing", string(raw))
	}
	if ackWork {
		if res.AcknowledgedWork == nil || res.AcknowledgedWork.Acknowledged != 2 || !res.AcknowledgedWork.Verified || !res.AcknowledgedWork.Passed {
			t.Fatal("ack work evidence absent", string(raw))
		}
		journal, e := os.ReadFile(filepath.Join(outDir, "acknowledged-work.jsonl"))
		if e != nil || len(strings.Split(strings.TrimSpace(string(journal)), "\n")) != 4 {
			t.Fatal("durable receipts absent", e, string(journal))
		}
	}
	if diagnosisMode && (res.Diagnosis == nil || !res.Diagnosis.Verified || !res.Diagnosis.Passed) {
		t.Fatal("diagnosis evidence absent", string(raw))
	}
	wantHits := 5
	if replayMode {
		wantHits = 6
	}
	if diagnosisMode {
		wantHits = 6
	}
	if hits != wantHits {
		t.Fatalf("wanted5 actual native tool cycles got%d", hits)
	}
	audit, _ := os.ReadFile(filepath.Join(outDir, "gateway-audit.log"))
	expectedTools := []string{"http_get", "get_env", "set_env", "submit"}
	if process {
		expectedTools = []string{"http_get", "restart_app", "submit"}
	}
	if dependency {
		expectedTools = []string{"http_get", "service_status", "restart_service", "submit"}
	}
	if config {
		expectedTools = []string{"http_get", "service_http_get", "set_service_env", "submit"}
	}
	if nativePort {
		expectedTools = []string{"http_get", "service_status", "set_service_env", "submit"}
	}
	if isolation {
		expectedTools = []string{"http_get", "service_status", "reconnect_service", "submit"}
	}
	if cpu {
		expectedTools = []string{"http_get", "service_status", "restore_service_cpu", "submit"}
	}
	if fileConfig {
		expectedTools = []string{"http_get", "service_status", "set_service_config", "submit"}
	}
	if recoveryMode {
		expectedTools = []string{"http_get", "service_status", "restore_sqlite_backup", "submit"}
		history, e := os.ReadFile(filepath.Join(outDir, "sqlite-recovery.jsonl"))
		expectedRows := 3
		if replayMode {
			expectedRows = 4
		}
		if e != nil || len(strings.Split(strings.TrimSpace(string(history)), "\n")) != expectedRows {
			t.Fatal("archive/loss/restore evidence missing", e)
		}
	}
	for _, tool := range expectedTools {
		if !strings.Contains(string(audit), tool) {
			t.Errorf("missing%s", tool)
		}
	}

	if explicitSeed {
		seed, e := os.ReadFile(filepath.Join(outDir, "data-seed.json"))
		if e != nil || !strings.Contains(string(seed), `"content_verified": true`) {
			t.Fatal("seed readback evidence missing", e, string(seed))
		}
	}
	if multiservice {
		// Fresh second deployment reseeds a NEW volume, not a re-used dirty dataset.
		hits = 0
		second := outDir + "-repeat"
		for i, v := range args {
			if v == outDir {
				args[i] = second
			}
		}
		code, stdout, stderr = do(args...)
		if code != 0 {
			t.Fatalf("fresh repeat exit%d\n%s\n%s", code, stdout, stderr)
		}
		raw, e := os.ReadFile(filepath.Join(second, "result.json"))
		if e != nil || !strings.Contains(string(raw), `"passed": true`) {
			t.Fatal("repeat evidence", e, string(raw))
		}
		if json.Unmarshal(raw, &res) != nil || res.RuntimeInvariants == nil || !res.RuntimeInvariants.Passed || (explicitSeed && (res.DataVerification == nil || !res.DataVerification.Verified || !res.DataVerification.Passed)) {
			t.Fatal("repeat independent oracle evidence absent", string(raw))
		}
	}
	// runner already checks scoped leftovers and fails scoring on cleanup errors.
}
