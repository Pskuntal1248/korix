package main

import (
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
