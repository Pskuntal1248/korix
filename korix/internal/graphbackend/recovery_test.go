package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
	"strings"
	"testing"
)

func TestRecoveryHelperLeastPrivilegeOwnershipAndFailureChecks(t *testing.T) {
	for _, mode := range []string{"snapshot", "missing", "verify", "restore", "drop", "bad-volume", "bad-image", "bad-cleanup"} {
		t.Run(mode, func(t *testing.T) {
			b := NewOS("run-12345678", "unused", pol())
			data := dataseed.Plan{Config: dataseed.Config{Service: "db", Volume: "data", Database: "/data/records.sqlite"}, Mount: "/data"}
			b.dataPlan = &data
			b.recoveryPlan = &sqliterecovery.Plan{Config: sqliterecovery.Config{Service: "db", Volume: "archive", Archive: "/recovery/current.sqlite", Table: "records"}, Mount: "/recovery", Data: data}
			b.recoveryHash = strings.Repeat("a", 64)
			op := mode
			if strings.HasPrefix(mode, "bad-") {
				op = "verify"
			}
			if op == "snapshot" {
				b.recoveryHash = ""
			}
			helper := false
			b.Exec = func(c context.Context, a ...string) (string, error) {
				switch a[0] {
				case "volume":
					if mode == "bad-volume" {
						return `[]`, nil
					}
					name := a[len(a)-1]
					return fmt.Sprintf(`[{"Name":%q,"Labels":{"korix.run":"run-12345678","korix.managed":"true"}}]`, name), nil
				case "run":
					helper = true
					line := strings.Join(a, " ")
					for _, required := range []string{"--network none", "--read-only", "--cap-drop ALL", "--security-opt no-new-privileges"} {
						if !strings.Contains(line, required) {
							t.Fatal(line)
						}
					}
					dataRO := strings.Contains(line, "dst=/data,volume-nocopy,readonly")
					archiveRO := strings.Contains(line, "dst=/recovery,volume-nocopy,readonly")
					if dataRO != (op == "snapshot" || op == "missing" || op == "verify") || archiveRO != (op != "snapshot") {
						t.Fatal("wrong helper mount permissions", line)
					}
					return `{"confirmed":true,"sha256":"` + strings.Repeat("a", 64) + `"}`, nil
				case "container":
					if mode == "bad-image" {
						return "bad", nil
					}
					return "sha256:" + strings.Repeat("b", 64), nil
				case "rm":
					if mode == "bad-cleanup" {
						return "", fmt.Errorf("unavailable")
					}
				}
				return "", nil
			}
			_, e := b.recoveryOperation(context.Background(), op)
			if (e != nil) != strings.HasPrefix(mode, "bad-") {
				t.Fatal(mode, e)
			}
			if mode == "bad-volume" && helper {
				t.Fatal("effect before ownership")
			}
		})
	}
}

func TestRestoreFailedIntentPreventsStopAndLatchesRetry(t *testing.T) {
	b := NewOS("run-12345678", "unused", pol())
	data := dataseed.Plan{Config: dataseed.Config{Service: "db", Volume: "data", Database: "/data/records.sqlite"}, Mount: "/data"}
	b.dataPlan = &data
	b.recoveryPlan = &sqliterecovery.Plan{Config: sqliterecovery.Config{Service: "db", Volume: "archive", Archive: "/recovery/current.sqlite", Table: "records"}, Mount: "/recovery", Data: data}
	b.recoveryGrant = true
	b.recoveryLost = true
	b.recoveryHash = strings.Repeat("a", 64)
	calls := 0
	b.Exec = func(_ context.Context, a ...string) (string, error) {
		calls++
		switch a[0] {
		case "volume":
			name := a[len(a)-1]
			return fmt.Sprintf(`[{"Name":%q,"Labels":{"korix.run":"run-12345678","korix.managed":"true"}}]`, name), nil
		case "run":
			if !strings.Contains(strings.Join(a, " "), " missing ") {
				t.Fatal("effect before intent", a)
			}
			return `{"confirmed":true,"sha256":"` + strings.Repeat("a", 64) + `"}`, nil
		case "container":
			return "sha256:" + strings.Repeat("b", 64), nil
		case "rm":
			return "", nil
		}
		t.Fatal("stop/effect before intent", a)
		return "", nil
	}
	b.RecoverySink = func(ev sqliterecovery.Event) error {
		if ev.State != "restore_intent" {
			t.Fatal(ev)
		}
		return fmt.Errorf("disk full")
	}
	if _, e := b.RestoreSQLiteBackup(context.Background(), "db"); e == nil || b.EvidenceError() == nil || b.recoveryRestored {
		t.Fatal("missing intent did not latch")
	}
	before := calls
	if _, e := b.RestoreSQLiteBackup(context.Background(), "db"); e == nil || calls != before {
		t.Fatal("retry inspected/effected")
	}
	if _, e := b.ReplayAcknowledgedWork(context.Background(), "db"); e == nil || calls != before {
		t.Fatal("replay after failed restore")
	}
}
