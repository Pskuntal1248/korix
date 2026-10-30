package main

// Joined synthetic datagen test: reviewed plan -> bounded HTTP adapter
// against a LOCAL synthetic generate server -> fail-closed validation ->
// confirmed scratch-target load. No network, no real key, no schema
// disclosure: the server is httptest-local and the key is a test literal
// asserted absent from errors.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/datagen"
	"github.com/Pskuntal1248/korix/internal/schemadisc"
)

func writeJoinPlan(t *testing.T, dir string) string {
	t.Helper()
	p := datagen.BuildPlan(schemadisc.Parse(map[string]string{"schema.sql": loadFixtureDDL}), 3)
	if len(p.Blockers) != 0 {
		t.Fatalf("fixture plan must be unblocked: %v", p.Blockers)
	}
	pb, _ := json.Marshal(p)
	pp := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(pp, pb, 0o644); err != nil {
		t.Fatal(err)
	}
	return pp
}

func fakeGenerateServer(t *testing.T, badCount bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/api/generate.json") {
			w.WriteHeader(404)
			return
		}
		if r.URL.Query().Get("key") == "" || r.URL.Query().Get("array") != "true" || r.URL.Query().Get("count") == "" {
			w.WriteHeader(400)
			return
		}
		var body struct {
			Fields []map[string]any `json:"fields"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(400)
			return
		}
		var rows []map[string]any
		n := 3
		if badCount {
			n = 2
		}
		isUser := false
		for _, f := range body.Fields {
			if f["name"] == "username" {
				isUser = true
			}
		}
		for i := 1; i <= n; i++ {
			if isUser {
				rows = append(rows, map[string]any{"id": i, "username": fmt.Sprintf("u%d", i), "password": "pw"})
			} else {
				rows = append(rows, map[string]any{"id": i, "author_id": i, "created": "d", "title": "t", "body": "b"})
			}
		}
		_ = json.NewEncoder(w).Encode(rows)
	}))
}

func TestDataGenerateAndLoadJoinSynthetic(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	planPath := writeJoinPlan(t, dir)
	pb, _ := os.ReadFile(planPath)
	sum := sha256.Sum256(pb)
	srv := fakeGenerateServer(t, false)
	defer srv.Close()
	t.Setenv("TEST_MOCKAROO_KEY", "test-key-literal")

	rowsPath := filepath.Join(dir, "rows.json")
	var out, errw strings.Builder
	code := dataGenerateCmd([]string{"--plan", planPath, "--out", rowsPath, "--key-env", "TEST_MOCKAROO_KEY",
		"--confirm-schema-disclosure", hex.EncodeToString(sum[:]), "--confirm-surrogate-keys", "--base-url", srv.URL}, &out, &errw)
	if code != 0 {
		t.Fatalf("generate exit %d: %s", code, errw.String())
	}

	db := filepath.Join(dir, "app.db")
	if o, err := exec.Command("python3", "-c",
		"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); c.executescript(sys.argv[2]); c.commit(); c.close()",
		db, loadFixtureDDL).CombinedOutput(); err != nil {
		t.Fatalf("create db: %v %s", err, o)
	}
	out.Reset()
	errw.Reset()
	code = dataLoadCmd([]string{"--plan", planPath, "--rows", rowsPath, "--db", db,
		"--confirm-surrogate-keys", "--confirm-scratch-target"}, &out, &errw)
	if code != 0 {
		t.Fatalf("load exit %d: %s", code, errw.String())
	}
	q, _ := exec.Command("python3", "-c",
		"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]);"+
			" print(c.execute('SELECT COUNT(*) FROM user').fetchone()[0], c.execute('SELECT COUNT(*) FROM post WHERE author_id NOT IN (SELECT id FROM user)').fetchone()[0])",
		db).CombinedOutput()
	if strings.TrimSpace(string(q)) != "3 0" {
		t.Fatalf("loaded db must have 3 users and 0 dangling FK rows: %s", q)
	}
}

func TestDataGenerateRefusesBadConsentAndBadData(t *testing.T) {
	requirePython3(t)
	dir := t.TempDir()
	planPath := writeJoinPlan(t, dir)
	t.Setenv("TEST_MOCKAROO_KEY", "test-key-literal")

	// Consent binding: wrong digest refuses before any request.
	var out, errw strings.Builder
	code := dataGenerateCmd([]string{"--plan", planPath, "--out", filepath.Join(dir, "r.json"), "--key-env", "TEST_MOCKAROO_KEY",
		"--confirm-schema-disclosure", strings.Repeat("0", 64), "--confirm-surrogate-keys"}, &out, &errw)
	if code != 3 || !strings.Contains(errw.String(), "digest") {
		t.Fatalf("wrong digest must refuse: %d %s", code, errw.String())
	}

	// Bad generated data fails validation and writes no rows file.
	srv := fakeGenerateServer(t, true)
	defer srv.Close()
	pb, _ := os.ReadFile(planPath)
	sum := sha256.Sum256(pb)
	out.Reset()
	errw.Reset()
	code = dataGenerateCmd([]string{"--plan", planPath, "--out", filepath.Join(dir, "r.json"), "--key-env", "TEST_MOCKAROO_KEY",
		"--confirm-schema-disclosure", hex.EncodeToString(sum[:]), "--confirm-surrogate-keys", "--base-url", srv.URL}, &out, &errw)
	if code != 3 {
		t.Fatalf("bad generated data must refuse: %d", code)
	}
	if strings.Contains(errw.String(), "test-key-literal") {
		t.Fatalf("key must never appear in errors: %s", errw.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "r.json")); !os.IsNotExist(err) {
		t.Fatal("refused generation must not write a rows file")
	}
}

var _ = context.Background
