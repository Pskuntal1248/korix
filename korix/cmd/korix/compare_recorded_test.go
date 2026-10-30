package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recordedFixture(t *testing.T, usage string) string {
	t.Helper()
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "finite-a001"), 0700)
	os.WriteFile(filepath.Join(d, "experiment.json"), []byte(`{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":true,"stop":"verified_repair"}`), 0600)
	os.WriteFile(filepath.Join(d, "finite-a001", "result.json"), []byte(`{"passed":true,"scored":true,"verdict":{"passed":true,"score":100,"results":[{"id":"private-check"}]}}`), 0600)
	if usage != "" {
		os.WriteFile(filepath.Join(d, "finite-a001", "model-usage.json"), []byte(usage), 0600)
	}
	return d
}
func TestRecordedComparisonPreservesUnknownAndNoRanking(t *testing.T) {
	a := recordedFixture(t, "")
	b := recordedFixture(t, `{"calls":0,"provider_reported_usd":0,"cost_complete":true,"tokens_complete":true}`)
	code, out, errs := do("compare-recorded-experiments", a, b)
	if code != 0 || !strings.Contains(out, `"comparable": false`) || !strings.Contains(out, `"aggregate_model_calls": null`) || !strings.Contains(out, `"aggregate_model_calls": 0`) || strings.Contains(out, a) || strings.Contains(out, "private-check") || !strings.Contains(out, `"independent_grades"`) {
		t.Fatal(code, out, errs)
	}
	if code, _, _ := do("compare-recorded-experiments", a, a); code != 3 {
		t.Fatal("duplicate evidence accepted")
	}
	os.WriteFile(filepath.Join(b, "experiment.json"), []byte(`{"stop":"invented"}`), 0600)
	code, out, errs = do("compare-recorded-experiments", a, b)
	if code != 3 || out != "" {
		t.Fatal("partial invalid comparison", code, out, errs)
	}
	if code, _, _ := do("compare-recorded-experiments", a); code != 2 {
		t.Fatal("missing pair accepted")
	}
}
