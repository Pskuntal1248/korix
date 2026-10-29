package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/datagen"
	"github.com/Pskuntal1248/korix/internal/schemadisc"
)

const loadFixtureDDL = `
CREATE TABLE user (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL,
  password TEXT NOT NULL
);
CREATE TABLE post (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  author_id INTEGER NOT NULL,
  created TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  FOREIGN KEY (author_id) REFERENCES user (id)
);
`

func writeLoadFixtures(t *testing.T, dir string) (planPath, rowsPath, dbPath string) {
	t.Helper()
	p := datagen.BuildPlan(schemadisc.Parse(map[string]string{"schema.sql": loadFixtureDDL}), 3)
	if len(p.Blockers) != 0 {
		t.Fatalf("fixture plan must be unblocked: %v", p.Blockers)
	}
	pb, _ := json.Marshal(p)
	planPath = filepath.Join(dir, "plan.json")
	if err := os.WriteFile(planPath, pb, 0o644); err != nil {
		t.Fatal(err)
	}
	rows := datagen.RowSet{
		"user": {
			{"id": 1, "username": "ana", "password": "pw1"},
			{"id": 2, "username": "bob", "password": "pw2"},
			{"id": 3, "username": "cyd", "password": "pw3"},
		},
		"post": {
			{"id": 1, "author_id": 2, "created": "2026-01-01", "title": "t1", "body": "b1"},
			{"id": 2, "author_id": 1, "created": "2026-01-02", "title": "t2", "body": "b2"},
			{"id": 3, "author_id": 3, "created": "2026-01-03", "title": "t3", "body": "b3"},
		},
	}
	rbj, _ := json.Marshal(rows)
	rowsPath = filepath.Join(dir, "rows.json")
	if err := os.WriteFile(rowsPath, rbj, 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath = filepath.Join(dir, "app.db")
	if out, err := exec.Command("python3", "-c",
		"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); c.executescript(sys.argv[2]); c.commit(); c.close()",
		dbPath, loadFixtureDDL).CombinedOutput(); err != nil {
		t.Fatalf("create fixture db: %v %s", err, out)
	}
	return planPath, rowsPath, dbPath
}

func requirePython3(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available on this machine")
	}
}

func TestDataLoadAppliesTransactionally(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	plan, rows, db := writeLoadFixtures(t, dir)
	var out, errw bytes.Buffer
	code := dataLoadCmd([]string{"--plan", plan, "--rows", rows, "--db", db, "--confirm-surrogate-keys", "--confirm-scratch-target"}, &out, &errw)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	var res struct {
		Loaded bool           `json:"loaded"`
		Counts map[string]int `json:"counts"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.Loaded {
		t.Fatalf("output: %s", out.String())
	}
	if res.Counts["user"] != 3 || res.Counts["post"] != 3 {
		t.Fatalf("counts: %v", res.Counts)
	}
	q, err := exec.Command("python3", "-c",
		"import sqlite3,sys,json; c=sqlite3.connect(sys.argv[1]);"+
			" n=c.execute('SELECT COUNT(*) FROM post WHERE author_id NOT IN (SELECT id FROM user)').fetchone()[0];"+
			" print(json.dumps({'dangling': n}))", db).CombinedOutput()
	if err != nil {
		t.Fatalf("query: %v %s", err, q)
	}
	if !strings.Contains(string(q), `"dangling": 0`) {
		t.Fatalf("dangling FK rows: %s", q)
	}
}

func TestDataLoadRefusesWithoutSurrogateConfirm(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	plan, rows, db := writeLoadFixtures(t, dir)
	var out, errw bytes.Buffer
	code := dataLoadCmd([]string{"--plan", plan, "--rows", rows, "--db", db, "--confirm-scratch-target"}, &out, &errw)
	if code != 3 || !strings.Contains(errw.String(), "surrogate key not confirmed") {
		t.Fatalf("exit %d err %s", code, errw.String())
	}
}

func TestDataLoadRefusesNonEmptyTarget(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	plan, rows, db := writeLoadFixtures(t, dir)
	var out, errw bytes.Buffer
	if code := dataLoadCmd([]string{"--plan", plan, "--rows", rows, "--db", db, "--confirm-surrogate-keys", "--confirm-scratch-target"}, &out, &errw); code != 0 {
		t.Fatalf("first load exit %d", code)
	}
	out.Reset()
	errw.Reset()
	code := dataLoadCmd([]string{"--plan", plan, "--rows", rows, "--db", db, "--confirm-surrogate-keys", "--confirm-scratch-target"}, &out, &errw)
	if code != 3 || !strings.Contains(errw.String(), "empty_target violated") {
		t.Fatalf("second load must refuse: exit %d err %s", code, errw.String())
	}
}

// TestApplyScriptRollsBackOnConstraintFailure bypasses ValidateLoad (which
// would reject the dangling FK up front) to prove the database-level
// guarantee: PRAGMA foreign_keys=ON fires inside the transaction and the
// rollback leaves no partial rows, including the already-inserted parent.
func TestApplyScriptRollsBackOnConstraintFailure(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	_, _, db := writeLoadFixtures(t, dir)
	payload := `{"api_version":"korix/datagen-plan-v1alpha1","inserts":[` +
		`{"table":"user","columns":["id","username","password"],"rows":[[1,"ana","pw1"]]},` +
		`{"table":"post","columns":["id","author_id","created","title","body"],"rows":[[1,99,"2026-01-01","t","b"]]}` +
		`]}`
	out, err := exec.Command("python3", "-c", applyScript, db, payload).CombinedOutput()
	if err == nil {
		t.Fatalf("dangling FK must fail the apply: %s", out)
	}
	q, qerr := exec.Command("python3", "-c",
		"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]);"+
			" print(c.execute('SELECT COUNT(*) FROM user').fetchone()[0], c.execute('SELECT COUNT(*) FROM post').fetchone()[0])",
		db).CombinedOutput()
	if qerr != nil {
		t.Fatalf("query: %v %s", qerr, q)
	}
	if strings.TrimSpace(string(q)) != "0 0" {
		t.Fatalf("rollback must leave no partial rows, got: %s", q)
	}
}

// TestDataLoadRefusesMissingTarget proves the loader never creates a
// database file at an unapproved path.
func TestDataLoadRefusesMissingTarget(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	plan, rows, _ := writeLoadFixtures(t, dir)
	missing := filepath.Join(dir, "does-not-exist.db")
	var out, errw bytes.Buffer
	code := dataLoadCmd([]string{"--plan", plan, "--rows", rows, "--db", missing, "--confirm-surrogate-keys", "--confirm-scratch-target"}, &out, &errw)
	if code != 3 || !strings.Contains(errw.String(), "never creates databases") {
		t.Fatalf("missing target must refuse: exit %d err %s", code, errw.String())
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("loader must not create the target file: %v", err)
	}
}

func TestDataLoadRefusesWithoutScratchConfirm(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	plan, rows, db := writeLoadFixtures(t, dir)
	var out, errw bytes.Buffer
	code := dataLoadCmd([]string{"--plan", plan, "--rows", rows, "--db", db, "--confirm-surrogate-keys"}, &out, &errw)
	if code != 3 || !strings.Contains(errw.String(), "--confirm-scratch-target") {
		t.Fatalf("scratch attestation must be required: exit %d err %s", code, errw.String())
	}
	// Empty-target consistency check passed (db is empty) yet load was
	// refused: the check must not act as an authorization guarantee.
	q, _ := exec.Command("python3", "-c",
		"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT COUNT(*) FROM user').fetchone()[0])",
		db).CombinedOutput()
	if strings.TrimSpace(string(q)) != "0" {
		t.Fatalf("refused load must leave the db untouched: %s", q)
	}
}

// TestDataLoadFollowsSymlinkToRealTarget proves path identity: a symlinked
// --db resolves to and mutates the real file, and the output reports the
// resolved path rather than the link.
func TestDataLoadFollowsSymlinkToRealTarget(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	plan, rows, db := writeLoadFixtures(t, dir)
	link := filepath.Join(dir, "link.db")
	if err := os.Symlink(db, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	var out, errw bytes.Buffer
	code := dataLoadCmd([]string{"--plan", plan, "--rows", rows, "--db", link, "--confirm-surrogate-keys", "--confirm-scratch-target"}, &out, &errw)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	if !strings.Contains(out.String(), db) {
		t.Fatalf("output must report the resolved real path %s: %s", db, out.String())
	}
	q, _ := exec.Command("python3", "-c",
		"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT COUNT(*) FROM user').fetchone()[0])",
		db).CombinedOutput()
	if strings.TrimSpace(string(q)) != "3" {
		t.Fatalf("real target must hold the rows: %s", q)
	}
}
