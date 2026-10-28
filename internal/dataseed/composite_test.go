package dataseed

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const composite = `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"tenant","type":"TEXT","primary_key":true},{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[["alpha",1,"seed-v1"],["beta",1,"other"]]}]}`

func TestActualCompositeIdentityPreservation(t *testing.T) {
	for _, sql := range []string{"", `INSERT INTO records VALUES('alpha',2,'new')`, `UPDATE records SET value='changed' WHERE tenant='beta' AND id=1`, `DELETE FROM records WHERE tenant='beta' AND id=1`, `UPDATE records SET tenant='gamma' WHERE tenant='beta' AND id=1`} {
		t.Run(sql, func(t *testing.T) {
			p, e := Parse(strings.NewReader(composite))
			if e != nil {
				t.Fatal(e)
			}
			if e = ValidateVerificationPolicy("preserve-original", p); e != nil {
				t.Fatal(e)
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "db.sqlite")
			if out, e := exec.Command("python3", "apply.py", path, composite).CombinedOutput(); e != nil {
				t.Fatal(string(out), e)
			}
			if sql != "" {
				if out, e := exec.Command("python3", "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.execute(sys.argv[2]);c.commit();c.close()`, path, sql).CombinedOutput(); e != nil {
					t.Fatal(string(out), e)
				}
			}
			run := func(c context.Context, a ...string) (string, error) {
				out, e := exec.CommandContext(c, a[0], a[1:]...).Output()
				return string(out), e
			}
			target := Target{Service: "db", RunID: "run-composite", Volume: "korix-run-composite-data", Mount: dir, Database: path}
			before, _ := os.ReadFile(path)
			v, e := VerifyPolicy(context.Background(), target, p, "preserve-original", run)
			after, _ := os.ReadFile(path)
			want := sql == "" || strings.HasPrefix(sql, "INSERT")
			if e != nil || !v.Verified || v.Passed != want || string(before) != string(after) {
				t.Fatal(v, e)
			}
			v, e = Verify(context.Background(), target, p, run)
			if e != nil || v.Passed != (sql == "") {
				t.Fatal("exact widened", v, e)
			}
		})
	}
}
func TestCompositeIdentityDuplicatesAndNullRefused(t *testing.T) {
	for _, raw := range []string{strings.Replace(composite, `["beta",1,"other"]`, `["alpha",1,"other"]`, 1), strings.Replace(composite, `["beta",1,"other"]`, `[null,1,"other"]`, 1)} {
		p, e := Parse(strings.NewReader(raw))
		if e == nil && ValidateVerificationPolicy("preserve-original", p) == nil {
			t.Fatal("invalid tuple accepted")
		}
	}
}
