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
	"regexp"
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
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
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
	// scriptedTools is the exact non-LLM tool order the scripted provider asks
	// for; structured gateway evidence is compared against it.
	scriptedTools := func() []string {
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
			// The gateway refuses any mutation before the diagnosis phase is
			// submitted, so submit_diagnosis comes before the repair call.
			names = []string{names[0], names[1], "submit_diagnosis", names[2], names[3], "submit"}
		}
		return names
	}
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
		names := scriptedTools()
		if hits >= len(names) {
			t.Error("unexpected call")
			w.WriteHeader(400)
			return
		}
		// step selects the argument shape of the pre-diagnosis script; with a
		// diagnosis the call order is [0 1 diagnosis 2 3 submit].
		step := hits
		if diagnosisMode {
			switch {
			case hits == 3:
				step = 2
			case hits == 4:
				step = 3
			}
		}
		args := "{}"
		if step == 0 || step == 3 || (process && step == 1) {
			path := "/"
			if multiservice {
				path = "/records"
			}
			args = fmt.Sprintf(`{"path":%q}`, path)
		}
		if step == 2 && !process && !dependency {
			args = `{"key":"APP_MODE","value":"ok"}`
		}
		if dependency && (step == 1 || step == 2) {
			args = `{"service":"db"}`
		}
		if config && (step == 1 || step == 3) {
			args = `{"service":"db","path":"/records"}`
		}
		if (nativePort || isolation || cpu) && step == 1 {
			args = `{"service":"db"}`
		}
		if (config || nativePort) && step == 2 {
			args = `{"service":"db","key":"RECORDS_MODE","value":"ok"}`
		}
		if (isolation || cpu) && step == 2 {
			args = `{"service":"db"}`
		}
		if replayMode && (step == 3 || step == 4) {
			if step == 3 {
				args = `{"service":"db"}`
			} else {
				args = `{"path":"/records"}`
			}
		}
		if recoveryMode && step == 2 {
			args = `{"service":"db"}`
		}
		if diagnosisMode && hits == 2 {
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
	// Every run with a model broker carries a mandatory aggregate ledger. Left
	// implicit, the token allowance is maxCalls*maxTokens, which one or two
	// worst-case reserves (serialized request + reply cap) already exceed. Grant
	// an explicit aggregate, as native_integration_test.go does.
	if strings.Contains(input, "maxTokens: 512,") {
		input = strings.Replace(input, "maxTokens: 512,", "maxTokens: 512, maxTotalTokens: 200000,", 1)
	} else {
		input = strings.Replace(input, "maxTokens: 512\n", "maxTokens: 512\n    maxTotalTokens: 200000\n", 1)
	}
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
		// The audit log redacts set_service_config as the canonical
		// set_service_env line; the real tool identity is asserted below from
		// the structured tool-actions.jsonl.
		expectedTools = []string{"http_get", "service_status", "submit"}
	}
	if recoveryMode {
		expectedTools = []string{"http_get", "service_status", "restore_sqlite_backup", "submit"}
		wantStates := []string{"snapshot_verified", "table_loss_confirmed", "restore_intent", "restore_verified"}
		if replayMode {
			wantStates = []string{"snapshot_verified", "table_loss_confirmed", "restore_intent", "restore_snapshot_verified", "replay_verified"}
		}
		assertRecoveryJournal(t, filepath.Join(outDir, "sqlite-recovery.jsonl"), wantStates)
		if replayMode {
			assertReplayJournal(t, filepath.Join(outDir, "acknowledged-replay.jsonl"), res.AcknowledgedWork.Acknowledged)
		}
	}
	for _, tool := range expectedTools {
		if !strings.Contains(string(audit), tool) {
			t.Errorf("missing%s", tool)
		}
	}
	if fileConfig {
		got, want := acceptedActionTools(t, outDir), scriptedTools()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("accepted tool order from tool-actions.jsonl\n got  %v\n want %v", got, want)
		}
		if !recoveryMode {
			const redacted = "call: set_service_env (service/key/value withheld)"
			if n := strings.Count("\n"+string(audit), "\n"+redacted+"\n"); n != 1 {
				t.Fatalf("expected exactly one canonical redacted config audit line, got %d: %s", n, audit)
			}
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

// liveAction is the real tool-actions.jsonl row schema (gateway.Action).
type liveAction struct {
	Sequence    uint64 `json:"sequence"`
	Tool        string `json:"tool"`
	Stage       string `json:"stage"`
	Status      int    `json:"status"`
	OutputBytes int    `json:"output_bytes"`
	At          string `json:"occurred_at"`
}

// acceptedActionTools returns the non-LLM tools, in call order, whose structured
// record shows exactly one started row followed by one ended row with status
// 200. Any gap, reorder, duplicate, unfinished call or non-200 outcome (LLM
// calls included) fails the test.
func acceptedActionTools(t *testing.T, outDir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(outDir, "tool-actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	open := map[uint64]string{}
	var last uint64
	var tools []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var a liveAction
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&a); err != nil {
			t.Fatalf("tool-actions.jsonl row does not match the action schema: %v: %s", err, line)
		}
		switch a.Stage {
		case "started":
			if _, dup := open[a.Sequence]; dup || a.Sequence <= last {
				t.Fatalf("tool-actions.jsonl sequence %d repeated or out of order", a.Sequence)
			}
			last = a.Sequence
			open[a.Sequence] = a.Tool
		case "ended":
			if tool, ok := open[a.Sequence]; !ok || tool != a.Tool {
				t.Fatalf("tool-actions.jsonl ended row %d %s has no matching started row", a.Sequence, a.Tool)
			}
			delete(open, a.Sequence)
			if a.Status != http.StatusOK {
				t.Fatalf("tool call %d %s was not accepted: status %d", a.Sequence, a.Tool, a.Status)
			}
			if a.Tool != "llm" {
				tools = append(tools, a.Tool)
			}
		default:
			t.Fatalf("unknown action stage %q", a.Stage)
		}
	}
	if len(open) != 0 {
		t.Fatalf("tool calls started but never ended: %v", open)
	}
	return tools
}

var archiveHash = regexp.MustCompile(`^[a-f0-9]{64}$`)

// assertRecoveryJournal checks the exact ordered SQLite recovery states, with
// restore_intent required before any restore effect and one archive identity
// carried by every record.
func assertRecoveryJournal(t *testing.T, path string, wantStates []string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("archive/loss/restore evidence missing", err)
	}
	var states []string
	hash := ""
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var ev sqliterecovery.Event
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&ev); err != nil {
			t.Fatalf("recovery journal row invalid: %v: %s", err, line)
		}
		if !archiveHash.MatchString(ev.ArchiveSHA256) {
			t.Fatalf("recovery journal row lacks a sha256 archive identity: %s", line)
		}
		if hash == "" {
			hash = ev.ArchiveSHA256
		} else if ev.ArchiveSHA256 != hash {
			t.Fatalf("recovery journal mixes archive identities: %s", raw)
		}
		states = append(states, ev.State)
	}
	if strings.Join(states, ",") != strings.Join(wantStates, ",") {
		t.Fatalf("recovery journal states\n got  %v\n want %v", states, wantStates)
	}
}

// assertReplayJournal checks the replay protection record: each acknowledged
// request is replayed exactly once, intent before acknowledgement, in order,
// with distinct request identities.
func assertReplayJournal(t *testing.T, path string, acknowledged int) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("replay evidence missing", err)
	}
	var rows []ackwork.Event
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var ev ackwork.Event
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&ev); err != nil {
			t.Fatalf("replay journal row invalid: %v: %s", err, line)
		}
		rows = append(rows, ev)
	}
	if acknowledged < 1 || len(rows) != 2*acknowledged {
		t.Fatalf("replay journal wants %d intent/acknowledged pairs, got %d rows: %s", acknowledged, len(rows), raw)
	}
	seen := map[string]bool{}
	for i := 0; i < acknowledged; i++ {
		in, ack := rows[2*i], rows[2*i+1]
		if in.Sequence != i+1 || ack.Sequence != i+1 || in.State != "intent" || ack.State != "acknowledged" || in.RequestSHA256 != ack.RequestSHA256 || !archiveHash.MatchString(in.RequestSHA256) || seen[in.RequestSHA256] {
			t.Fatalf("replay journal pair %d invalid: %s", i+1, raw)
		}
		seen[in.RequestSHA256] = true
	}
}
