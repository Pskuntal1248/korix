package ledger

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLedgerRoundTripAndUnfinished(t *testing.T) {
	p := filepath.Join(t.TempDir(), "phases.jsonl")
	l, err := Open(p, "run1")
	if err != nil {
		t.Fatal(err)
	}
	end := l.Start("setup")
	end("ok", "", "")
	end("error", "x", "y") // second call must be ignored
	_ = l.Start("agent")   // never ended: the run "died" here
	l.Close()

	recs, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("want 3 records, got %d: %+v", len(recs), recs)
	}
	if recs[1].Status != "ok" || recs[1].Run != "run1" {
		t.Fatalf("%+v", recs[1])
	}
	if got := Unfinished(recs); !reflect.DeepEqual(got, []string{"agent"}) {
		t.Fatalf("unfinished = %v", got)
	}
}

func TestReadSkipsTornLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "p.jsonl")
	good := `{"run":"r","phase":"setup","event":"start"}` + "\n"
	if err := os.WriteFile(p, []byte(good+`{"run":"r","pha`), 0o600); err != nil {
		t.Fatal(err)
	}
	recs, err := Read(p)
	if err != nil || len(recs) != 1 {
		t.Fatalf("recs=%v err=%v", recs, err)
	}
}

func TestPersistenceFailureIsRetained(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.jsonl"), "run")
	if err != nil {
		t.Fatal(err)
	}
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	end := l.Start("setup")
	if l.Err() == nil {
		t.Fatal("closed ledger failure hidden")
	}
	first := l.Err()
	end("ok", "", "")
	if l.Err() != first {
		t.Fatal("first persistence error lost")
	}
}
func TestObserverFailureRetained(t *testing.T) {
	l, e := Open(filepath.Join(t.TempDir(), "l"), "run")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	l.Observe(func(Record) error { return os.ErrPermission })
	l.Start("setup")
	if l.Err() == nil {
		t.Fatal("observer failure lost")
	}
}
