package dataseed

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfirmedAbsentTableStillChecksEveryOtherTableAndFinalStrict(t *testing.T) {
	p, e := Parse(strings.NewReader(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"lost","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[1]]},{"name":"kept","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[7]]}]}`))
	if e != nil {
		t.Fatal(e)
	}
	db := filepath.Join(t.TempDir(), "data.sqlite")
	target := Target{Service: "db", RunID: "run-12345678", Volume: "korix-run-12345678-data", Mount: filepath.Dir(db), Database: db}
	run := func(c context.Context, a ...string) (string, error) {
		out, e := exec.CommandContext(c, "python3", a[1:]...).CombinedOutput()
		return string(out), e
	}
	if _, e = Apply(context.Background(), target, p, run); e != nil {
		t.Fatal(e)
	}
	mutate := func(sql string) {
		out, e := exec.Command("python3", "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.executescript(sys.argv[2]);c.commit();c.close()`, db, sql).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(out))
		}
	}
	mutate("DROP TABLE lost;")
	v, e := VerifyAbsentTable(context.Background(), target, p, "exact", "lost", run)
	if e != nil || !v.Passed {
		t.Fatal(v, e)
	}
	v, e = Verify(context.Background(), target, p, run)
	if e != nil || v.Passed {
		t.Fatal("final oracle excused intended loss", v, e)
	}
	mutate("DELETE FROM kept;")
	v, e = VerifyAbsentTable(context.Background(), target, p, "exact", "lost", run)
	if e != nil || v.Passed {
		t.Fatal("unrelated loss excused", v, e)
	}
}
