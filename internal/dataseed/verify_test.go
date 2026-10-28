package dataseed

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestActualReadOnlySQLiteOracleDetectsAppIndependentCorruption(t *testing.T) {
	p, _ := Parse(strings.NewReader(fixture))
	dir := t.TempDir()
	path := filepath.Join(dir, "db.sqlite")
	if out, e := exec.Command("python3", "apply.py", path, fixture).CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	targe := Target{Service: "db", RunID: "run-12345678", Volume: "korix-run-12345678-records", Mount: dir, Database: path}
	run := func(c context.Context, a ...string) (string, error) {
		cmd := exec.CommandContext(c, a[0], a[1:]...)
		b, e := cmd.Output()
		return string(b), e
	}
	v, e := Verify(context.Background(), targe, p, run)
	if e != nil || !v.Passed || !v.Verified {
		t.Fatal(v, e)
	}
	// Actual DB changes while an HTTP cache could still claim the original rows.
	for _, sql := range []string{"UPDATE records SET value='changed' WHERE id=1", "DELETE FROM records WHERE id=2", "INSERT INTO records VALUES(3,'extra')", "DROP TABLE records"} {
		cmd := exec.Command("python3", "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute(sys.argv[2]);c.commit()`, path, sql)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
		before, _ := os.ReadFile(path)
		v, e = Verify(context.Background(), targe, p, run)
		after, _ := os.ReadFile(path)
		if e != nil || v.Passed || !v.Verified || string(before) != string(after) {
			t.Fatal(v, e, "oracle mutated DB")
		}
	}
}
func TestVerificationDoesNotCreateMissingDBAndRefusesFalseConfirmation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing.sqlite")
	if out, e := exec.Command("python3", "verify.py", path, fixture).CombinedOutput(); e == nil {
		t.Fatal(string(out))
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("oracle created DB")
	}
	p, _ := Parse(strings.NewReader(fixture))
	target := Target{Service: "db", RunID: "run-12345678", Volume: "korix-run-12345678-records", Mount: "/data", Database: "/data/db.sqlite"}
	for _, reply := range []string{`{"verified":false,"passed":true}`, `{"verified":true,"passed":true,"tables_checked":0}`, `{"verified":true,"passed":true,"tables_checked":2}`, `not json`} {
		if _, e := Verify(context.Background(), target, p, func(context.Context, ...string) (string, error) { return reply, nil }); e == nil {
			t.Fatal(reply)
		}
	}
	good, _ := json.Marshal(map[string]any{"verified": true, "passed": true, "tables_checked": 1})
	if v, e := Verify(context.Background(), target, p, func(context.Context, ...string) (string, error) { return string(good), nil }); e != nil || !v.Passed {
		t.Fatal(v, e)
	}
}
