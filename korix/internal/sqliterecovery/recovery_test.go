package sqliterecovery

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestActualBackupLossRestoreAndRefusals(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	db := filepath.Join(dir, "records.sqlite")
	archive := filepath.Join(t.TempDir(), "snapshot.sqlite")
	cmd := exec.Command(python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);c.executescript("CREATE TABLE records(id INTEGER PRIMARY KEY,value TEXT);INSERT INTO records VALUES(1,'original');INSERT INTO records VALUES(2,'accepted');CREATE TABLE unrelated(id INTEGER);INSERT INTO unrelated VALUES(7);");c.commit();c.close()`, db)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	p := Plan{Config: Config{Archive: archive, Table: "records"}, Data: dataseed.Plan{Config: dataseed.Config{Database: db}}}
	run := func(c context.Context, a ...string) (string, error) {
		cmd := exec.CommandContext(c, python, a[1:]...)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Log(string(out))
		}
		return string(out), e
	}
	hash, e := Run(context.Background(), p, "snapshot", "", run)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Run(context.Background(), p, "snapshot", "", run); e == nil {
		t.Fatal("replaced archive")
	}
	if _, e = Run(context.Background(), p, "drop", strings.Repeat("0", 64), run); e == nil {
		t.Fatal("bad archive accepted")
	}
	if _, e = Run(context.Background(), p, "drop", hash, run); e != nil {
		t.Fatal(e)
	}
	if _, e = Run(context.Background(), p, "missing", hash, run); e != nil {
		t.Fatal(e)
	}
	if _, e = Run(context.Background(), p, "drop", hash, run); e == nil {
		t.Fatal("repeated injection")
	}
	if _, e = Run(context.Background(), p, "restore", hash, run); e != nil {
		t.Fatal(e)
	}
	cmd = exec.Command(python, "-c", `import sqlite3,sys;c=sqlite3.connect(sys.argv[1]);assert c.execute("SELECT * FROM records ORDER BY id").fetchall()==[(1,'original'),(2,'accepted')];assert c.execute("SELECT * FROM unrelated").fetchall()==[(7,)];c.close()`, db)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	if _, e = Run(context.Background(), p, "missing", hash, run); e == nil {
		t.Fatal("false missing")
	}
	os.WriteFile(archive+"-wal", []byte("unexpected"), 0600)
	if _, e = Run(context.Background(), p, "restore", hash, run); e == nil {
		t.Fatal("WAL accepted")
	}
	os.Remove(archive + "-wal")
	os.Rename(archive, archive+"-original")
	os.Symlink(archive+"-original", archive)
	if _, e = Run(context.Background(), p, "restore", hash, run); e == nil {
		t.Fatal("symlink accepted")
	}
}

func TestRecoveryPlanRefusesArchiveExposureAndUndeclaredLoss(t *testing.T) {
	d := dataseed.Plan{Mount: "/data", Config: dataseed.Config{Service: "db", Volume: "data"}, Prepared: dataseed.Prepared{Fixture: dataseed.Fixture{Tables: []dataseed.Table{{Name: "records"}}}}}
	valid := Config{Service: "db", Volume: "archive", Archive: "/recovery/current.sqlite", Table: "records"}
	for _, mode := range []string{"ok", "writeable", "shared", "same-data", "wrong-service", "unknown-table", "nested", "outside"} {
		t.Run(mode, func(t *testing.T) {
			c := valid
			g := application.ComposePlan{Mounts: map[string][]application.Mount{"db": {{Volume: "archive", Target: "/recovery", ReadOnly: true}}}}
			switch mode {
			case "writeable":
				g.Mounts["db"][0].ReadOnly = false
			case "shared":
				g.Mounts["other"] = g.Mounts["db"]
			case "same-data":
				c.Volume = "data"
			case "wrong-service":
				c.Service = "other"
			case "unknown-table":
				c.Table = "not_declared"
			case "nested":
				c.Archive = "/recovery/sub/current.sqlite"
			case "outside":
				c.Archive = "/outside/current.sqlite"
			}
			_, e := Prepare(c, g, d)
			if (e == nil) != (mode == "ok") {
				t.Fatal(mode, e)
			}
		})
	}
}
