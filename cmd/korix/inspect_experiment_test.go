package main

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/runner"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectExperimentRecordedOnlyAndMissingDistinct(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":true,"stop":"verified_repair"}`), 0600)
	code, out, err := do("inspect-experiment", "--out", d)
	if code != 0 || !strings.Contains(out, `"complete_recorded_evidence": false`) {
		t.Fatal(code, out, err)
	}
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	p := filepath.Join(d, "finite-a001", "result.json")
	os.WriteFile(p, []byte(`{"passed":true,"scored":true,"private":"secret-marker"}`), 0600)
	code, out, err = do("inspect-experiment", "--out", d)
	if code != 0 || strings.Contains(out, "secret-marker") || !strings.Contains(out, `"complete_recorded_evidence": true`) {
		t.Fatal(code, out, err)
	}
	os.WriteFile(p, []byte(`{"passed":false,"scored":true}`), 0600)
	if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
		t.Fatal("inconsistent verdict", code)
	}
	os.Remove(p)
	os.Symlink("/etc/passwd", p)
	code, out, _ = do("inspect-experiment", "--out", d)
	if code != 3 {
		t.Fatal("unsafe evidence accepted", code, out)
	}
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"../../escape","verified":true}]}`), 0600)
	if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
		t.Fatal("path escape", code)
	}
}

func TestInspectExperimentUnknownUsageNotZero(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":true,"stop":"verified_repair"}`), 0600)
	os.WriteFile(filepath.Join(d, "finite-a001", "result.json"), []byte(`{"passed":true,"scored":true}`), 0600)
	code, out, errs := do("inspect-experiment", "--out", d)
	if code != 0 || !strings.Contains(out, `"aggregate_provider_reported_usd": null`) || !strings.Contains(out, `"aggregate_tokens": null`) {
		t.Fatal(code, out, errs)
	}
	usage := filepath.Join(d, "finite-a001", "model-usage.json")
	os.WriteFile(usage, []byte(`{"calls":1,"provider_reported_usd":0,"cost_complete":true,"input_tokens":0,"output_tokens":0,"total_tokens":0,"token_measured_calls":1,"tokens_complete":true}`), 0600)
	code, out, errs = do("inspect-experiment", "--out", d)
	if code != 0 || !strings.Contains(out, `"aggregate_provider_reported_usd": 0`) || !strings.Contains(out, `"aggregate_tokens": 0`) {
		t.Fatal(code, out, errs)
	}
	os.WriteFile(usage, []byte(`{"calls":1,"provider_reported_usd":0,"cost_complete":false,"tokens_complete":false}`), 0600)
	code, out, errs = do("inspect-experiment", "--out", d)
	if code != 0 || !strings.Contains(out, `"aggregate_provider_reported_usd": null`) || !strings.Contains(out, `"aggregate_tokens": null`) {
		t.Fatal(code, out, errs)
	}
	os.WriteFile(usage, []byte(`{"calls":-1}`), 0600)
	if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
		t.Fatal("negative usage", code)
	}
}

func TestInspectExperimentRejectsInconsistentTokens(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":true,"stop":"verified_repair"}`), 0600)
	os.WriteFile(filepath.Join(d, "finite-a001", "result.json"), []byte(`{"passed":true,"scored":true}`), 0600)
	for _, usage := range []string{`{"calls":1,"token_measured_calls":1,"tokens_complete":true}`, `{"calls":1,"token_measured_calls":1,"input_tokens":10,"output_tokens":5,"total_tokens":1}`, `{"calls":1,"token_measured_calls":0,"total_tokens":0}`} {
		os.WriteFile(filepath.Join(d, "finite-a001", "model-usage.json"), []byte(usage), 0600)
		if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
			t.Fatal("inconsistent tokens accepted", usage, code)
		}
	}
}

func TestInspectExperimentPhaseEvidence(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":true,"stop":"verified_repair"}`), 0600)
	os.WriteFile(filepath.Join(d, "finite-a001", "result.json"), []byte(`{"passed":true,"scored":true,"diagnosis":{"verified":true,"submitted":true,"passed":true,"reason":"matched","scope":"exact authored labels"}}`), 0600)
	phase := filepath.Join(d, "finite-a001", "agent-phase-usage.json")
	for _, body := range []string{`{"current":"submitted","diagnosis":{"calls":1,"model_calls":2}}`, `{"current":"invalid"}`, `{"current":"submitted","repair":{"timeout_seconds":3601}}`} {
		os.WriteFile(phase, []byte(body), 0600)
		if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
			t.Fatal(body, code)
		}
	}
	os.WriteFile(phase, []byte(`{"observed":true,"current":"submitted","diagnosis_submitted":true,"diagnosis":{"calls":2,"model_calls":1},"repair":{"calls":4,"model_calls":2}}`), 0600)
	code, out, errw := do("inspect-experiment", "--out", d)
	if code != 0 || !strings.Contains(out, `"diagnosis_submitted": true`) || !strings.Contains(out, `"reason": "matched"`) {
		t.Fatal(code, out, errw)
	}
}

func TestInspectExperimentUnrecordedStoppedAttemptCannotHaveCompleteTotals(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":false,"verified":true}],"passed":false,"stop":"agent_execution_error"}`), 0600)
	os.WriteFile(filepath.Join(d, "finite-a001", "result.json"), []byte(`{"passed":false,"scored":true}`), 0600)
	os.WriteFile(filepath.Join(d, "finite-a001", "model-usage.json"), []byte(`{"calls":1,"provider_reported_usd":0,"cost_complete":true,"input_tokens":0,"output_tokens":0,"total_tokens":0,"token_measured_calls":1,"tokens_complete":true}`), 0600)
	code, out, errw := do("inspect-experiment", "--out", d)
	if code != 0 || !strings.Contains(out, `"aggregate_provider_reported_usd": null`) || !strings.Contains(out, `"aggregate_model_calls": null`) || !strings.Contains(out, `"aggregate_tokens": null`) || !strings.Contains(out, `"complete_recorded_evidence": false`) {
		t.Fatal(code, out, errw)
	}
}

func TestInspectIndependentGradeProjectionOmitsPrivateChecks(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":true,"stop":"verified_repair"}`), 0600)
	result := filepath.Join(d, "finite-a001", "result.json")
	body := `{"passed":true,"scored":true,"fault_manifested":true,"baseline":{"passed":true,"score":100,"results":[{"id":"private-baseline-check"}]},"fault_verdict":{"passed":false,"score":0,"results":[{"id":"private-symptom"}]},"verdict":{"passed":true,"score":100,"results":[{"id":"private-business-rule","message":"secret-app-data"}]},"injections":[{"applied":true,"evidence":"private-runtime-id"}]}`
	os.WriteFile(result, []byte(body), 0600)
	code, out, errs := do("inspect-experiment", "--out", d)
	if code != 0 || !strings.Contains(out, `"injections_applied": 1`) || !strings.Contains(out, `"weighted_score": 100`) || !strings.Contains(out, `"preservation": null`) || strings.Contains(out, "private-") || strings.Contains(out, "secret-app-data") {
		t.Fatal(code, out, errs)
	}
	os.WriteFile(result, []byte(strings.Replace(body, `"score":100`, `"score":101`, 1)), 0600)
	if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
		t.Fatal("invalid score accepted")
	}
}

func TestInspectGradeMissingScoreNotMeasuredZero(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":true,"stop":"verified_repair"}`), 0600)
	for _, body := range []string{`{"passed":true,"scored":true,"verdict":{"passed":true}}`, `{"passed":true,"scored":true,"verdict":{"passed":true,"score":0}}`} {
		os.WriteFile(filepath.Join(d, "finite-a001", "result.json"), []byte(body), 0600)
		code, out, errs := do("inspect-experiment", "--out", d)
		want := `"weighted_score": null`
		if strings.Contains(body, `"score":0`) {
			want = `"weighted_score": 0`
		}
		if code != 0 || !strings.Contains(out, want) {
			t.Fatal(code, out, errs)
		}
	}
}

func TestInspectStabilityCountsNotArbitraryText(t *testing.T) {
	d := recordedFixture(t, "")
	p := filepath.Join(d, "finite-a001", "result.json")
	os.WriteFile(p, []byte(`{"passed":true,"scored":true,"stability":{"planned":2,"samples":2,"verified":true,"passed":true,"elapsed":"private-marker","rows":[{"sequence":1,"passed":true},{"sequence":2,"passed":true}]}}`), 0600)
	code, out, errs := do("inspect-experiment", "--out", d)
	if code != 0 || strings.Contains(out, "private-marker") || !strings.Contains(out, `"samples": 2`) {
		t.Fatal(code, out, errs)
	}
	os.WriteFile(p, []byte(`{"passed":true,"scored":true,"stability":{"planned":2,"samples":1,"verified":true,"passed":true,"rows":[{}]}}`), 0600)
	if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
		t.Fatal("incomplete stable success accepted")
	}
}

func TestInspectRejectsMalformedStabilityRows(t *testing.T) {
	d := recordedFixture(t, "")
	p := filepath.Join(d, "finite-a001", "result.json")
	for _, row := range []string{`{"sequence":2,"passed":true}`, `{"sequence":1,"passed":true,"checks":1,"failed_checks":2}`, `{"sequence":1,"passed":true,"data_checked":true,"data_passed":false}`, `{"sequence":1,"passed":false}`} {
		body := `{"passed":true,"scored":true,"stability":{"planned":2,"samples":2,"verified":true,"passed":true,"rows":[` + row + `,{"sequence":2,"passed":true}]}}`
		os.WriteFile(p, []byte(body), 0600)
		if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
			t.Fatal("invalid stability row", row)
		}
	}
}

func TestInspectWorkloadCountsOmitPrivateEvidenceAndRejectFalseTotals(t *testing.T) {
	d := recordedFixture(t, "")
	p := filepath.Join(d, "finite-a001", "result.json")
	valid := `{"passed":true,"scored":true,"baseline_workload":{"samples":2,"requests":2,"failed":0,"passed":true,"elapsed":"PRIVATE","verdicts":[{"passed":true,"results":[{"id":"PRIVATE","passed":true,"detail":"SECRET"}]},{"passed":true,"results":[{"id":"PRIVATE","passed":true}]}]},"during_workload":{"verified":true,"samples":2,"requests":2,"failed":1,"stopped":true,"budget_exhausted":false,"rows":[{"sequence":1,"at":"PRIVATE","requests":1,"failed":0},{"sequence":2,"requests":1,"failed":1}]}}`
	os.WriteFile(p, []byte(valid), 0600)
	code, out, e := do("inspect-experiment", "--out", d)
	if code != 0 || strings.Contains(out, "PRIVATE") || strings.Contains(out, "SECRET") || !strings.Contains(out, `"baseline_workload": {`) || !strings.Contains(out, `"during_workload": {`) {
		t.Fatal(code, out, e)
	}
	for _, bad := range []string{strings.Replace(valid, `"failed":0,"passed":true`, `"failed":1,"passed":true`, 1), strings.Replace(valid, `"sequence":2`, `"sequence":1`, 1), strings.Replace(valid, `"stopped":true`, `"stopped":false`, 1), strings.Replace(valid, `"requests":2,"failed":1`, `"requests":3,"failed":1`, 1)} {
		os.WriteFile(p, []byte(bad), 0600)
		if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
			t.Fatal("invalid workload report admitted", bad)
		}
	}
}

func TestRecordedPartialWorkloadIsNotExperimentSuccess(t *testing.T) {
	raw := []byte(`{"passed":false,"scored":false,"failure_reason":"during_workload_unverifiable","baseline_workload":{"samples":0,"requests":0,"failed":0,"passed":true},"during_workload":{"verified":false,"samples":1,"requests":0,"failed":0,"stopped":true,"rows":[{"sequence":1,"requests":0,"failed":0,"infrastructure_error":true}]}}`)
	var r runner.Result
	if e := json.Unmarshal(raw, &r); e != nil {
		t.Fatal(e)
	}
	g, e := projectRecordedGrade(r, raw)
	if e != nil || r.Passed || r.Scored || g.BaselineWorkload == nil || g.BaselineWorkload.Samples != 0 || g.DuringWorkload == nil || g.DuringWorkload.Verified {
		t.Fatal(g, e)
	}
}
