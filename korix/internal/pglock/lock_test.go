package pglock

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) dataseed.Prepared {
	t.Helper()
	p, e := dataseed.Parse(strings.NewReader(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[[1,"seed-v1"]]}]}`))
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestLockContractNoArbitrarySQLOrPID(t *testing.T) {
	p := fixture(t)
	for _, c := range []Contract{{Run: "bad", Table: "records"}, {Run: "run-native-lock", Table: "other"}, {Run: "run-native-lock", Table: "records;DROP"}} {
		if _, e := c.HoldSQL(p); e == nil {
			t.Fatal(c)
		}
	}
	c := Contract{Run: "run-native-lock", Table: "records"}
	calls := 0
	x := func(context.Context, string) (string, error) { calls++; return `[]`, nil }
	if e := c.Release(context.Background(), p, Holder{PID: 1}, x); e == nil || calls != 1 {
		t.Fatal("unbound backend termination", e, calls)
	}
}
func TestNativePostgresExclusiveLockAndExactRelease(t *testing.T) {
	bin := os.Getenv("KORIX_NATIVE_POSTGRES")
	if bin == "" {
		t.Skip("explicit PG binaries required")
	}
	root := t.TempDir()
	data := filepath.Join(root, "data")
	sock := filepath.Join(root, "sock")
	os.Mkdir(sock, 0700)
	run := func(args ...string) {
		t.Helper()
		out, e := exec.Command(filepath.Join(bin, args[0]), args[1:]...).CombinedOutput()
		if e != nil {
			t.Fatal(args[0], string(out), e)
		}
	}
	run("initdb", "-D", data, "-A", "trust", "--no-locale")
	run("pg_ctl", "-D", data, "-l", filepath.Join(root, "server.log"), "-o", "-h '' -k "+sock, "-w", "start")
	defer exec.Command(filepath.Join(bin, "pg_ctl"), "-D", data, "-m", "immediate", "-w", "stop").Run()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	x := func(c context.Context, sql string) (string, error) {
		cmd := exec.CommandContext(c, filepath.Join(bin, "psql"), "-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-h", sock, "-d", "postgres")
		cmd.Stdin = strings.NewReader(sql)
		out, e := cmd.CombinedOutput()
		return string(out), e
	}
	p := fixture(t)
	if e := postgresdata.Seed(ctx, p, x); e != nil {
		t.Fatal(e)
	}
	c := Contract{Run: "run-native-lock", Table: "records"}
	sql, e := c.HoldSQL(p)
	if e != nil {
		t.Fatal(e)
	}
	holder := exec.CommandContext(ctx, filepath.Join(bin, "psql"), "-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-h", sock, "-d", "postgres", "-c", sql)
	if e = holder.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { holder.Process.Kill(); holder.Wait() }()
	var h Holder
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h, e = c.Inspect(ctx, p, x)
		if e == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e != nil {
		t.Fatal(e)
	}
	if status, e := c.Probe(ctx, p, x); e != nil || status != "blocked" {
		t.Fatal("lock-specific read probe", status, e)
	}
	if _, e = postgresdata.InspectServer(ctx, x); e != nil {
		t.Fatal("server unhealthy during lock", e)
	}
	out, e := x(ctx, `BEGIN READ ONLY; SET LOCAL lock_timeout='100ms'; SELECT * FROM records; COMMIT;`)
	if e == nil || !strings.Contains(out, "lock timeout") {
		t.Fatal("business table did not block", out, e)
	}
	bad := h
	bad.PID++
	if e = c.Release(ctx, p, bad, x); e == nil {
		t.Fatal("wrong PID accepted")
	}
	if _, e = c.Inspect(ctx, p, x); e != nil {
		t.Fatal("wrong target attempt released holder", e)
	}
	if e = c.Release(ctx, p, h, x); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		if status, e := c.Probe(ctx, p, x); e != nil || status != "readable" {
			t.Fatal(status, e)
		}
		v, e := postgresdata.Verify(ctx, p, "exact", x)
		if e != nil || !v.Passed {
			t.Fatal("readability/data not restored", v, e)
		}
	}
	if e = c.Release(ctx, p, h, x); e == nil {
		t.Fatal("duplicate release accepted")
	}
	if _, e = x(ctx, "DROP TABLE records;"); e != nil {
		t.Fatal(e)
	}
	if _, e = c.Probe(ctx, p, x); e == nil {
		t.Fatal("missing table treated as lock/readable")
	}

}

func TestLockProbeNeverConvertsUnknownToBlockedOrHealthy(t *testing.T) {
	p := fixture(t)
	c := Contract{Run: "run-native-lock", Table: "records"}
	ctx := context.Background()
	for _, out := range []string{"", `{}`, `[{"pid":1}]`, `[{"pid":1,"started":"x","name":"other","granted":true,"mode":"AccessExclusiveLock","table":"records"}]`} {
		calls := 0
		_, e := c.Probe(ctx, p, func(context.Context, string) (string, error) {
			calls++
			if calls == 1 {
				return "canceling statement due to lock timeout", fmt.Errorf("synthetic sql failure")
			}
			return out, nil
		})
		if e == nil {
			t.Fatal("unbound lock masked unknown", out)
		}
	}
	for _, reply := range []string{"", "korix_table_readable\nextra", "relation does not exist", "lock timeout", "f"} {
		if _, e := c.Probe(ctx, p, func(context.Context, string) (string, error) { return reply, nil }); e == nil {
			t.Fatal("malformed readable accepted", reply)
		}
	}
	// PID reuse with a different backend_start is not the injected holder.
	want := Holder{PID: 7, Started: "before", Name: c.Name(), Granted: true, Mode: "AccessExclusiveLock", Table: "records"}
	calls := 0
	err := c.Release(ctx, p, want, func(context.Context, string) (string, error) {
		calls++
		return `[{"pid":7,"started":"after","name":"korix-lock-run-native-lock","granted":true,"mode":"AccessExclusiveLock","table":"records"}]`, nil
	})
	if err == nil || calls != 1 {
		t.Fatal("PID reused target terminated", err, calls)
	}
}
