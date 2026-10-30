package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectIncompletePrivateHistoryAndSymlinkRefusal(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "ledger.jsonl"), []byte("{\"phase\":\"agent\",\"event\":\"start\"}\n"), 0600)
	os.WriteFile(filepath.Join(d, "trajectory-private.jsonl"), []byte("{\"stage\":\"started\",\"request\":{\"tool\":\"set_env\",\"args\":{\"value\":\"private-history-marker\"}}}\n"), 0600)
	code, view, se := do("inspect-run", "--out", d)
	if code != 0 || strings.Contains(view, "private-history-marker") || !strings.Contains(view, "result.json") {
		t.Fatal(code, view, se)
	}
	code, view, se = do("inspect-run", "--out", d, "--private-trajectory")
	if code != 0 || !strings.Contains(view, "private-history-marker") {
		t.Fatal(code, view, se)
	}
	os.Symlink("/etc/passwd", filepath.Join(d, "result.json"))
	code, _, _ = do("inspect-run", "--out", d)
	if code != 3 {
		t.Fatal("symlink artifact accepted", code)
	}
}
func TestInspectNeverInventsResultFromEmptyDirectory(t *testing.T) {
	if code, _, _ := do("inspect-run", "--out", t.TempDir()); code != 3 {
		t.Fatal(code)
	}
}

func TestInspectRuntimeIdentitiesAndMissingRemainDistinct(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "runtime-images.json"), []byte(`{"api_version":"korix/runtime-images-v1alpha1","images":[{"role":"app","local_id":"sha256:synthetic"}]}`), 0600)
	code, view, se := do("inspect-run", "--out", d)
	if code != 0 || !strings.Contains(view, "sha256:synthetic") || !strings.Contains(view, "result.json") {
		t.Fatal(code, view, se)
	}
}

func TestInspectAckIntentsWithoutResultNeverInventsCompletion(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "acknowledged-work.jsonl"), []byte(`{"sequence":1,"state":"intent","wall":"2026-10-28T00:00:00Z","request_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`+"\n"), 0600)
	os.WriteFile(filepath.Join(d, "run-contract.json"), []byte(`{"api_version":"korix/run-contract-v1alpha1","acknowledged":{"rows":2,"sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}`), 0600)
	code, view, se := do("inspect-run", "--out", d)
	if code != 0 || !strings.Contains(view, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") || !strings.Contains(view, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb") || !strings.Contains(view, "result.json") {
		t.Fatal(code, view, se)
	}
	os.WriteFile(filepath.Join(d, "acknowledged-work.jsonl"), []byte("{torn"), 0600)
	if code, _, _ := do("inspect-run", "--out", d); code != 3 {
		t.Fatal("torn receipt claimed readable", code)
	}
}

func TestInspectSourceBuildIntentIsReopenableButNotSuccess(t *testing.T) {
	d := t.TempDir()
	if e := appendSourceEvidence(filepath.Join(d, "source-repair.jsonl"), sourcerepair.Event{Stage: "repair_build_intent", Sequence: 2, SourceSHA256: "digest"}); e != nil {
		t.Fatal(e)
	}
	code, view, se := do("inspect-run", "--out", d)
	if code != 0 || !strings.Contains(view, "repair_build_intent") || !strings.Contains(view, "result.json") {
		t.Fatal(code, view, se)
	}
	os.WriteFile(filepath.Join(d, "source-repair.jsonl"), []byte("{torn"), 0600)
	if code, _, _ := do("inspect-run", "--out", d); code != 3 {
		t.Fatal("torn source evidence accepted")
	}
}

func TestInspectSourceRecoveryAfterInterruptedDeploymentDoesNotInventSuccess(t *testing.T) {
	d := t.TempDir()
	origin := t.TempDir()
	os.WriteFile(filepath.Join(origin, "Dockerfile"), []byte("FROM scratch\n"), 0600)
	os.WriteFile(filepath.Join(origin, "app.py"), []byte("original"), 0600)
	p, e := sourcerepair.Prepare(origin, sourcerepair.Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = sourcerepair.Materialize(context.Background(), origin, filepath.Join(d, "source-candidate"), p); e != nil {
		t.Fatal(e)
	}
	contract, _ := json.Marshal(map[string]any{"source": p})
	os.WriteFile(filepath.Join(d, "run-contract.json"), contract, 0600)
	image := "sha256:" + strings.Repeat("b", 64)
	for _, ev := range []sourcerepair.Event{{Stage: "snapshot", SourceSHA256: p.SHA256}, {Stage: "repair_build_intent", Sequence: 1, SourceSHA256: p.SHA256}, {Stage: "repair_built", Sequence: 1, SourceSHA256: p.SHA256, ImageID: image}, {Stage: "repair_deploy_intent", Sequence: 1, SourceSHA256: p.SHA256, ImageID: image}} {
		if e = appendSourceEvidence(filepath.Join(d, "source-repair.jsonl"), ev); e != nil {
			t.Fatal(e)
		}
	}
	code, view, se := do("inspect-run", "--out", d)
	if code != 0 || !strings.Contains(view, `"pending": "repair_deploy_intent"`) || !strings.Contains(view, `"resume_allowed": false`) || !strings.Contains(view, `"runtime_reconciliation_required": true`) {
		t.Fatal(code, view, se)
	}
	if _, e = os.Stat(filepath.Join(d, "result.json")); !os.IsNotExist(e) {
		t.Fatal("inspection fabricated result")
	}
}
