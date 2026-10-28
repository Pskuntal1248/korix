package postgresdata

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativePostgresSeedDirectOracleAndRestart(t *testing.T) {
	bin := os.Getenv("KORIX_NATIVE_POSTGRES")
	if bin == "" {
		t.Skip("explicit local PostgreSQL bin directory required")
	}
	root := t.TempDir()
	data := filepath.Join(root, "data")
	run := func(args ...string) string {
		t.Helper()
		out, e := exec.Command(filepath.Join(bin, args[0]), args[1:]...).CombinedOutput()
		if e != nil {
			t.Fatalf("%v: %s %v", args[0], out, e)
		}
		return string(out)
	}
	run("initdb", "-D", data, "-A", "trust", "--no-locale")
	socket := filepath.Join(root, "sock")
	os.Mkdir(socket, 0700)
	start := func() {
		run("pg_ctl", "-D", data, "-l", filepath.Join(root, "server.log"), "-o", "-h '' -k "+socket, "-w", "start")
	}
	stop := func() { run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop") }
	start()
	defer func() { exec.Command(filepath.Join(bin, "pg_ctl"), "-D", data, "-m", "immediate", "-w", "stop").Run() }()
	x := func(ctx context.Context, sql string) (string, error) {
		cmd := exec.CommandContext(ctx, filepath.Join(bin, "psql"), "-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-h", socket, "-d", "postgres")
		cmd.Stdin = strings.NewReader(sql)
		out, e := cmd.CombinedOutput()
		return string(out), e
	}
	fixture := `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[[1,"seed-v1"],[2,"quote ' and slash \\ safely"],[3,null]]}]}`
	p, e := dataseed.Parse(strings.NewReader(fixture))
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	identity, e := InspectServer(ctx, x)
	if e != nil {
		t.Fatal(e)
	}
	if e = Seed(ctx, p, x); e != nil {
		t.Fatal(e)
	}
	verify := func(policy string, want bool) {
		t.Helper()
		r, e := Verify(ctx, p, policy, x)
		if e != nil || !r.Verified || r.Passed != want || r.TablesChecked != 1 {
			t.Fatal(r, e)
		}
	}
	verify("exact", true)
	if e = Seed(ctx, p, x); e == nil {
		t.Fatal("existing DB reseeded")
	}
	stop()
	start()
	verify("exact", true)
	again, e := InspectServer(ctx, x)
	if e != nil || again.SystemIdentifier != identity.SystemIdentifier {
		t.Fatal("server identity changed", again, e)
	}
	if _, e = x(ctx, "INSERT INTO records VALUES (11,'accepted-eleven');"); e != nil {
		t.Fatal(e)
	}
	verify("exact", false)
	verify("preserve-original", true)
	acceptedRaw := strings.Replace(fixture, `[1,"seed-v1"]`, `[1,"seed-v1"],[11,"accepted-eleven"]`, 1)
	accepted, e := dataseed.Parse(strings.NewReader(acceptedRaw))
	if e != nil {
		t.Fatal(e)
	}
	stop()
	start()
	acceptedCheck, e := Verify(ctx, accepted, "preserve-original", x)
	if e != nil || !acceptedCheck.Passed {
		t.Fatal("accepted rows lost after restart", acceptedCheck, e)
	}
	if _, e = x(ctx, "DELETE FROM records WHERE id=11;"); e != nil {
		t.Fatal(e)
	}
	acceptedCheck, e = Verify(ctx, accepted, "preserve-original", x)
	if e != nil || acceptedCheck.Passed {
		t.Fatal("missing accepted row passed", acceptedCheck, e)
	}

	_, e = x(ctx, "UPDATE records SET value='wrong' WHERE id=1;")
	if e != nil {
		t.Fatal(e)
	}
	verify("preserve-original", false)
	_, e = x(ctx, "UPDATE records SET value='seed-v1' WHERE id=1; ALTER TABLE records ADD COLUMN extra TEXT;")
	if e != nil {
		t.Fatal(e)
	}
	verify("preserve-original", false)
	if _, e = x(ctx, "ALTER SYSTEM SET synchronous_commit=off; SELECT pg_reload_conf();"); e != nil {
		t.Fatal(e)
	}
	time.Sleep(100 * time.Millisecond)
	if _, e = InspectServer(ctx, x); e == nil {
		t.Fatal("disabled synchronous commit passed")
	}
	if _, e = Verify(ctx, p, "exact", func(context.Context, string) (string, error) { return "{}", nil }); e == nil {
		t.Fatal("malformed evidence passed")
	}
}

func TestFixedPostgresContractRefusesUnboundOrUnsupportedInputs(t *testing.T) {
	fixture := `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[[1,"x'); DROP TABLE records; --\\quoted"]]}]}`
	p, e := dataseed.Parse(strings.NewReader(fixture))
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	x := func(_ context.Context, sql string) (string, error) {
		calls++
		if !strings.Contains(sql, "standard_conforming_strings=on") || !strings.Contains(sql, "x''); DROP TABLE records; --") {
			t.Fatal("literal not escaped", sql)
		}
		return "", nil
	}
	if e = Seed(context.Background(), p, x); e != nil || calls != 1 {
		t.Fatal(e, calls)
	}
	drift := p
	drift.SHA256 = strings.Repeat("f", 64)
	if e = Seed(context.Background(), drift, x); e == nil || calls != 1 {
		t.Fatal("fixture drift executed")
	}
	realFixture := strings.Replace(fixture, `"type":"TEXT"`, `"type":"REAL"`, 1)
	realFixture = strings.Replace(realFixture, `"x'); DROP TABLE records; --\\quoted"`, `1.5`, 1)
	real, e := dataseed.Parse(strings.NewReader(realFixture))
	if e != nil {
		t.Fatal(e)
	}
	if e = Seed(context.Background(), real, x); e == nil {
		t.Fatal("REAL silently supported")
	}
	nulFixture := strings.Replace(fixture, `"x'); DROP TABLE records; --\\quoted"`, `"has\u0000nul"`, 1)
	nul, e := dataseed.Parse(strings.NewReader(nulFixture))
	if e != nil {
		t.Fatal(e)
	}
	if e = Seed(context.Background(), nul, x); e == nil {
		t.Fatal("NUL silently allowed")
	}
	if _, e = Verify(context.Background(), p, "unknown", x); e == nil {
		t.Fatal("unknown policy allowed")
	}
	if _, e = InspectServer(context.Background(), func(context.Context, string) (string, error) {
		return `{"system_identifier":"1","database":"postgres","writable":true,"fsync":true,"full_page_writes":true,"synchronous_commit":"off"}`, nil
	}); e == nil {
		t.Fatal("unsafe server state allowed")
	}
}
