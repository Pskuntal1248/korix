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

const fixture = `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[[1,"seed-v1"],[2,"O'Brien"]]}]}`

func TestDeclarativeFixtureValidation(t *testing.T) {
	p, e := Parse(strings.NewReader(fixture))
	if e != nil || p.Rows != 2 || len(p.SHA256) != 64 {
		t.Fatal(p, e)
	}
	for _, s := range []string{strings.Replace(fixture, `"records"`, `"records; DROP TABLE"`, 1), strings.Replace(fixture, `"INTEGER"`, `"INTEGER); ATTACH"`, 1), strings.Replace(fixture, `[1,"seed-v1"]`, `["wrong","seed-v1"]`, 1), strings.Replace(fixture, `"tables":`, `"sql":"SELECT 1","tables":`, 1)} {
		if _, e = Parse(strings.NewReader(s)); e == nil {
			t.Fatal("bad fixture admitted")
		}
	}
}
func TestActualSQLiteSeedReadbackAndFreshReset(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Skip("python3 required")
	}
	root := t.TempDir()
	for _, name := range []string{"first.sqlite", "second.sqlite"} {
		dir := filepath.Join(root, name+"-volume")
		os.Mkdir(dir, 0700)
		path := filepath.Join(dir, name)
		b, e := exec.Command(python, "apply.py", path, fixture).CombinedOutput()
		if e != nil {
			t.Fatal(string(b), e)
		}
		var report struct {
			Seeded    bool
			Rows      int
			Integrity string
		}
		if e = json.Unmarshal(b, &report); e != nil || !report.Seeded || report.Rows != 2 || report.Integrity != "ok" {
			t.Fatal(string(b), e)
		}
		read := `import sqlite3,sys,json; c=sqlite3.connect(sys.argv[1]); print(json.dumps(c.execute('select id,value from records order by id').fetchall())); c.execute('delete from records'); c.commit()`
		b, e = exec.Command(python, "-c", read, path).CombinedOutput()
		if e != nil || !strings.Contains(string(b), "seed-v1") || !strings.Contains(string(b), "O'Brien") {
			t.Fatal(string(b), e)
		}
		if b, e = exec.Command(python, "apply.py", path, fixture).CombinedOutput(); e == nil {
			t.Fatal("existing changed DB silently reset", string(b))
		}
	}
}
func TestAdapterRefusesUnownedOrEscapedTarget(t *testing.T) {
	p, _ := Parse(strings.NewReader(fixture))
	base := Target{Service: "db", RunID: "run-12345678", Volume: "korix-run-12345678-records", Mount: "/data", Database: "/data/records.sqlite"}
	for _, mutate := range []func(*Target){func(t *Target) { t.Database = "/data/../etc/db" }, func(t *Target) { t.Volume = "production-data" }, func(t *Target) { t.ReadOnly = true }, func(t *Target) { t.Database = "/outside/db" }} {
		target := base
		mutate(&target)
		calls := 0
		if _, e := Apply(context.Background(), target, p, func(context.Context, ...string) (string, error) { calls++; return "", nil }); e == nil || calls != 0 {
			t.Fatal("bad target reached executor", target, e, calls)
		}
	}
}

func TestApplyRejectsChangedPreparedFixtureBeforeExec(t *testing.T) {
	p, _ := Parse(strings.NewReader(fixture))
	p.Fixture.Tables[0].Rows[0][1] = json.RawMessage(`"changed"`)
	calls := 0
	_, e := Apply(context.Background(), Target{Service: "db", RunID: "run-12345678", Volume: "korix-run-12345678-records", Mount: "/data", Database: "/data/db.sqlite"}, p, func(context.Context, ...string) (string, error) { calls++; return "", nil })
	if e == nil || calls != 0 {
		t.Fatal(e, calls)
	}
}
func TestNullPrimaryKeyRejected(t *testing.T) {
	if _, e := Parse(strings.NewReader(strings.Replace(fixture, `[1,"seed-v1"]`, `[null,"seed-v1"]`, 1))); e == nil {
		t.Fatal("SQLite would auto-generate a key, changing seed identity")
	}
}
func TestNonemptyVolumeRefusesSeedWithoutDeletingAnything(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "keep.txt")
	os.WriteFile(file, []byte("keep"), 0600)
	if out, e := exec.Command("python3", "apply.py", filepath.Join(dir, "db.sqlite"), fixture).CombinedOutput(); e == nil {
		t.Fatal(string(out))
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "keep" {
		t.Fatal(string(b), e)
	}
	if _, e := os.Stat(filepath.Join(dir, "db.sqlite")); !os.IsNotExist(e) {
		t.Fatal("unexpected database", e)
	}
}
