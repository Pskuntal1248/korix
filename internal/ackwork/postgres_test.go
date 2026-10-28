package ackwork

import (
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPostgresACKExplicitVersionAndTypeLimits(t *testing.T) {
	seedRaw := `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[[1,"seed"]]}]}`
	seed, e := dataseed.Parse(strings.NewReader(seedRaw))
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	c := Config{Path: "/synthetic-write", Fixture: "ack.json", Timing: "after-fault"}
	raw := strings.Replace(strings.Replace(seedRaw, "korix/sqlite-fixture-v1alpha1", "korix/postgres-fixture-v1alpha1", 1), `[1,"seed"]`, `[11,"accepted"]`, 1)
	file := filepath.Join(root, c.Fixture)
	os.WriteFile(file, []byte(raw), 0600)
	p, e := PreparePostgres(root, c, seed, "preserve-original")
	if e != nil || p.Rows != 1 || p.Combined.Rows != 2 {
		t.Fatal(p, e)
	}
	if _, e = PreparePostgres(root, c, seed, "exact"); e == nil {
		t.Fatal("exact accepted work")
	}
	sqlite := strings.Replace(raw, "korix/postgres-fixture-v1alpha1", "korix/sqlite-fixture-v1alpha1", 1)
	os.WriteFile(file, []byte(sqlite), 0600)
	if _, e = PreparePostgres(root, c, seed, "preserve-original"); e == nil {
		t.Fatal("SQLite ACK version accepted for PG")
	}
	os.WriteFile(file, []byte(raw), 0600)
	if _, e = Prepare(root, c, dataseed.Plan{Prepared: seed, Config: dataseed.Config{VerificationPolicy: "preserve-original"}}); e == nil {
		t.Fatal("PG ACK version accepted for SQLite")
	}
	for _, bad := range []string{strings.Replace(raw, `"accepted"`, `"has\u0000nul"`, 1), strings.Replace(raw, `[11,"accepted"]`, `[1,"accepted"]`, 1), strings.Replace(raw, `"tables":`, `"unknown":true,"tables":`, 1), raw + " {}"} {
		os.WriteFile(file, []byte(bad), 0600)
		if _, e = PreparePostgres(root, c, seed, "preserve-original"); e == nil {
			t.Fatal("invalid PG ACK accepted")
		}
	}
	os.WriteFile(filepath.Join(root, "actual.json"), []byte(raw), 0600)
	os.Remove(file)
	os.Symlink("actual.json", file)
	if _, e = PreparePostgres(root, c, seed, "preserve-original"); e == nil {
		t.Fatal("symlink ACK accepted")
	}
}

func TestPostgresContinuityRejectsOldAcceptedIdentity(t *testing.T) {
	seedRaw := `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT"}],"rows":[[1,"seed"]]}]}`
	seed, e := dataseed.Parse(strings.NewReader(seedRaw))
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	write := func(name string, id string) {
		raw := strings.Replace(strings.Replace(seedRaw, "korix/sqlite-fixture-v1alpha1", "korix/postgres-fixture-v1alpha1", 1), `[1,"seed"]`, id, 1)
		os.WriteFile(filepath.Join(root, name), []byte(raw), 0600)
	}
	write("ack.json", `[11,"old"]`)
	old, e := PreparePostgres(root, Config{Path: "/write", Fixture: "ack.json"}, seed, "preserve-original")
	if e != nil {
		t.Fatal(e)
	}
	cfg := Config{Path: "/write", ReadPath: "/records", Timing: "after-repair", Fixture: "fresh.json"}
	write("fresh.json", `[11,"fresh"]`)
	if _, e = PreparePostgres(root, cfg, old.Combined, "preserve-original"); e == nil {
		t.Fatal("accepted identity reused")
	}
	write("fresh.json", `[21,"fresh"]`)
	fresh, e := PreparePostgres(root, cfg, old.Combined, "preserve-original")
	if e != nil || fresh.Combined.Rows != 3 {
		t.Fatal(fresh, e)
	}
}

func TestPostgresFreshPlanRetainsUnrelatedTables(t *testing.T) {
	raw := `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[1]]},{"name":"unaffected","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[99]]}]}`
	seed, e := dataseed.Parse(strings.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	write := `{"api_version":"korix/postgres-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[2]]}]}`
	os.WriteFile(filepath.Join(root, "fresh.json"), []byte(write), 0600)
	p, e := PreparePostgres(root, Config{Fixture: "fresh.json", Path: "/write", Timing: "after-repair", ReadPath: "/records"}, seed, "preserve-original")
	if e != nil || len(p.Prepared.Fixture.Tables) != 1 || len(p.Combined.Fixture.Tables) != 2 || p.Combined.Rows != 3 {
		t.Fatal(p, e)
	}
}
