package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCapacityProbeRequiresExplicitHelperConfirmation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "evidence.json")
	var out, errw bytes.Buffer
	if rc := capacityProbeCmd([]string{"--out", p}, &out, &errw); rc != 2 {
		t.Fatal(rc)
	}
	if _, e := os.Stat(p); !os.IsNotExist(e) {
		t.Fatal("unapproved capability probe must have no file/effect")
	}
}
