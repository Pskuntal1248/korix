package dataseed

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestActualSQLitePreservedOriginalsAllowOnlyOriginalIntegrity(t *testing.T) {
	for _, sql := range []string{"INSERT INTO records VALUES(3,'new-work')", "UPDATE records SET value='changed' WHERE id=1", "DELETE FROM records WHERE id=2", "ALTER TABLE records RENAME TO lost"} {
		t.Run(sql, func(t *testing.T) {
			p, e := Parse(strings.NewReader(fixture))
			if e != nil {
				t.Fatal(e)
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "db.sqlite")
			if out, e := exec.Command("python3", "apply.py", path, fixture).CombinedOutput(); e != nil {
				t.Fatal(string(out), e)
			}
			if out, e := exec.Command("python3", "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute(sys.argv[2]);c.commit();c.close()`, path, sql).CombinedOutput(); e != nil {
				t.Fatal(string(out), e)
			}
			target := Target{Service: "db", RunID: "run-12345678", Volume: "korix-run-12345678-records", Mount: dir, Database: path}
			before, _ := os.ReadFile(path)
			run := func(c context.Context, a ...string) (string, error) {
				out, e := exec.CommandContext(c, a[0], a[1:]...).Output()
				return string(out), e
			}
			v, e := VerifyPolicy(context.Background(), target, p, "preserve-original", run)
			after, _ := os.ReadFile(path)
			want := strings.HasPrefix(sql, "INSERT")
			if e != nil || !v.Verified || v.Passed != want || v.Policy != "preserve-original" || string(before) != string(after) {
				t.Fatal(v, e)
			}
			if want {
				v, e = Verify(context.Background(), target, p, run)
				if e != nil || v.Passed || v.Policy != "exact" {
					t.Fatal("strict default widened", v, e)
				}
			}
		})
	}
}
func TestPreservePolicyRequiresUnambiguousIdentity(t *testing.T) {
	for _, raw := range []string{strings.Replace(fixture, `"primary_key":true`, `"primary_key":false`, 1), strings.Replace(fixture, `[2,"O'Brien"]`, `[1,"other"]`, 1)} {
		p, e := Parse(strings.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		if e = ValidateVerificationPolicy("preserve-original", p); e == nil {
			t.Fatal("missing/duplicate identity accepted")
		}
	}
	p, _ := Parse(strings.NewReader(fixture))
	if e := ValidateVerificationPolicy("allow-everything", p); e == nil {
		t.Fatal("unknown policy")
	}
}
