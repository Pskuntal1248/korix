package dataseed

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestActualResetOracleRejectsExtraStateWithoutMutation(t *testing.T) {
	for _, change := range []string{"", "INSERT INTO records VALUES(3,'extra')", "CREATE TABLE extra (value TEXT)", "CREATE VIEW hidden AS SELECT * FROM records", "CREATE INDEX hidden ON records(value)", "CREATE TRIGGER hidden AFTER INSERT ON records BEGIN SELECT 1; END", "UPDATE records SET value='changed' WHERE id=1", "file"} {
		t.Run(change, func(t *testing.T) {
			p, err := Parse(strings.NewReader(fixture))
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "db.sqlite")
			if out, err := exec.Command("python3", "apply.py", path, fixture).CombinedOutput(); err != nil {
				t.Fatal(string(out), err)
			}
			if change == "file" {
				os.WriteFile(filepath.Join(dir, "extra"), []byte("x"), 0600)
			} else if change != "" {
				if out, err := exec.Command("python3", "-c", "import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute(sys.argv[2]);c.commit()", path, change).CombinedOutput(); err != nil {
					t.Fatal(string(out), err)
				}
			}
			before, _ := os.ReadFile(path)
			target := Target{Service: "db", RunID: "reset-test-1234", Volume: "korix-reset-test-1234-records", Mount: dir, Database: path}
			got, err := VerifyReset(context.Background(), target, p, func(c context.Context, args ...string) (string, error) {
				out, err := exec.CommandContext(c, args[0], args[1:]...).Output()
				return string(out), err
			})
			after, _ := os.ReadFile(path)
			if string(before) != string(after) {
				t.Fatal("oracle mutated database")
			}
			if change == "" {
				if err != nil || got != p.SHA256 {
					t.Fatal(got, err)
				}
			} else if err == nil {
				t.Fatal("extra state accepted")
			}
		})
	}
}
func TestResetOracleRefusesMissingAndFalseConfirmation(t *testing.T) {
	p, _ := Parse(strings.NewReader(fixture))
	dir := t.TempDir()
	path := filepath.Join(dir, "missing.sqlite")
	target := Target{Service: "db", RunID: "reset-test-1234", Volume: "korix-reset-test-1234-records", Mount: dir, Database: path}
	if _, err := VerifyReset(context.Background(), target, p, func(c context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(c, args[0], args[1:]...).Output()
		return string(out), err
	}); err == nil {
		t.Fatal("missing accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created missing database")
	}
	for _, reply := range []string{`{"verified":true}`, `{"passed":true}`, `{"verified":false,"passed":true}`, `bad`} {
		if _, err := VerifyReset(context.Background(), target, p, func(context.Context, ...string) (string, error) { return reply, nil }); err == nil {
			t.Fatal("false readback accepted", reply)
		}
	}
}
