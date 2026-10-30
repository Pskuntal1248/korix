package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareIsNotRunnableImport(t *testing.T) {
	r := t.TempDir()
	os.WriteFile(filepath.Join(r, "package.json"), []byte(`{"scripts":{"start":"DO_NOT_RUN"}}`), 0600)
	code, out, err := do("prepare", r)
	if code != 0 || err != "" || !strings.Contains(out, `"runnable": false`) || strings.Contains(out, "DO_NOT_RUN") {
		t.Fatal(code, out, err)
	}
	code, _, _ = do("prepare", "--max-metadata-bytes", "1", r)
	if code != 3 {
		t.Fatal("incomplete scan succeeded", code)
	}
}
func TestGeneratedAPIContractMatchesSource(t *testing.T) {
	code, out, err := do("api-contract")
	if code != 0 {
		t.Fatal(code, err)
	}
	b, e := os.ReadFile("../../docs/local-api-contract.json")
	if e != nil {
		t.Fatal(e)
	}
	if string(b) != out {
		t.Fatal("regenerate docs/local-api-contract.json using korix api-contract")
	}
}
