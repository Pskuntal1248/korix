package experiment

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func open(t *testing.T) *Ledger {
	t.Helper()
	l, e := OpenLedger(Budget{MaxUSD: 0.05, MaxCalls: 10, MaxTokens: 4096, MaxSteps: 50, MaxSeconds: 1800}, time.Date(2026, 10, 30, 4, 0, 0, 0, time.UTC))
	if e != nil {
		t.Fatal(e)
	}
	// Pin the test clock to its declared start. Budget expiry uses elapsed
	// time, so these accounting tests must not depend on the date they run.
	l.now = func() time.Time { return time.Date(2026, 10, 30, 4, 0, 0, 0, time.UTC) }
	return l
}

func TestReserveSettleAndRelease(t *testing.T) {
	l := open(t)
	id, e := l.Reserve("attempt-1", 0.004, 400)
	if e != nil {
		t.Fatal(e)
	}
	r := l.Remaining()
	if r.MaxUSD != 0.046 || r.MaxCalls != 9 || r.MaxTokens != 3696 {
		t.Fatal(r)
	}
	if e = l.Settle(id, 0.0012, 130); e != nil {
		t.Fatal(e)
	}
	r = l.Remaining()
	if r.MaxUSD != 0.0488 || r.MaxTokens != 3966 {
		t.Fatal("settle did not release the difference", r)
	}
}

func TestNoDoubleSettleAndUnknownIdentity(t *testing.T) {
	l := open(t)
	id, _ := l.Reserve("attempt-1", 0.004, 400)
	if e := l.Settle(id, 0.001, 100); e != nil {
		t.Fatal(e)
	}
	if e := l.Settle(id, 0.001, 100); e == nil {
		t.Fatal("double settle accepted")
	}
	if e := l.Settle(9999, 0.001, 100); e == nil {
		t.Fatal("unknown reservation settled")
	}
	if e := l.SettleUnknown(9999); e == nil {
		t.Fatal("unknown reservation settle-unknown accepted")
	}
}

func TestSettleValidatesConfirmedValues(t *testing.T) {
	l := open(t)
	id, _ := l.Reserve("attempt-1", 0.004, 400)
	for _, bad := range []struct {
		usd    float64
		tokens int
	}{{-0.1, 0}, {math.Inf(1), 0}, {math.NaN(), 0}, {0.001, -5}} {
		if e := l.Settle(id, bad.usd, bad.tokens); e == nil {
			t.Fatal("invalid confirmed usage accepted", bad)
		}
	}
	if e := l.Settle(id, 0.01, 999); e == nil {
		t.Fatal("above reserve usage allowed continuing")
	}
	if closed, _ := l.Closed(); !closed {
		t.Fatal("overage did not stop experiment")
	}
	if r := l.Remaining(); math.Abs(r.MaxUSD-0.04) > 1e-10 {
		t.Fatal("actual overage not recorded", r)
	}
}

func TestUnknownOutcomeStopsExperiment(t *testing.T) {
	l := open(t)
	id, _ := l.Reserve("attempt-1", 0.004, 400)
	if e := l.SettleUnknown(id); e != nil {
		t.Fatal(e)
	}
	if r := l.Remaining(); r.MaxUSD != 0.046 {
		t.Fatal("unknown billing released allowance", r)
	}
	closed, reason := l.Closed()
	if !closed || !strings.Contains(reason, "unknown") {
		t.Fatal(closed, reason)
	}
	if _, e := l.Reserve("attempt-2", 0.001, 10); e == nil {
		t.Fatal("effect allowed after unknown billing outcome")
	}
	if e := l.Step(); e == nil {
		t.Fatal("step allowed after unknown billing outcome")
	}
}

func TestRetriesConsumeAllowanceAndExhaustionCloses(t *testing.T) {
	l := open(t)
	for i := 0; i < 10; i++ {
		if _, e := l.Reserve("attempt-1", 0.004, 400); e != nil {
			t.Fatal(i, e)
		}
	}
	if _, e := l.Reserve("attempt-1", 0.004, 400); e == nil {
		t.Fatal("11th call allowed")
	}
	closed, reason := l.Closed()
	if !closed || !strings.Contains(reason, "exhausted") {
		t.Fatal(closed, reason)
	}
	if e := l.Step(); e == nil {
		t.Fatal("closed ledger allowed a step")
	}
}

func TestInvalidBudgetAndAttemptFailClosed(t *testing.T) {
	if _, e := OpenLedger(Budget{}, time.Now()); e == nil {
		t.Fatal("zero budget accepted")
	}
	l := open(t)
	for _, bad := range []string{"", "../x", "UPPER", strings.Repeat("a", 64)} {
		if _, e := l.Reserve(bad, 0.001, 10); e == nil {
			t.Fatal("bad attempt id accepted", bad)
		}
	}
	if _, e := l.Reserve("attempt-1", 0, 10); e == nil {
		t.Fatal("zero worst-case accepted")
	}
}

func TestStepAndTimeBounds(t *testing.T) {
	l, e := OpenLedger(Budget{MaxUSD: 1, MaxCalls: 100, MaxTokens: 100000, MaxSteps: 2, MaxSeconds: 3600}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if e = l.Step(); e != nil {
		t.Fatal(e)
	}
	if e = l.Step(); e != nil {
		t.Fatal(e)
	}
	if e = l.Step(); e == nil {
		t.Fatal("third step allowed past bound")
	}
}

func TestConcurrentReservationsNeverExceedAllowance(t *testing.T) {
	l := open(t)
	var wg sync.WaitGroup
	granted := make(chan int, 64)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if id, e := l.Reserve("attempt-1", 0.004, 400); e == nil {
				granted <- id
			}
		}()
	}
	wg.Wait()
	close(granted)
	n := 0
	for range granted {
		n++
	}
	if n != 10 {
		t.Fatal("concurrent reservations exceeded the 10-call allowance", n)
	}
	closed, _ := l.Closed()
	if !closed {
		t.Fatal("ledger not closed after concurrent exhaustion")
	}
}

func persistedBudget() Budget {
	return Budget{MaxUSD: 0.05, MaxCalls: 4, MaxTokens: 512, MaxSteps: 8, MaxSeconds: 600}
}

// Attempts, retries and process restarts attach to ONE shared budget:
// spend accounted by an earlier attempt is never reset by reopening.
func TestPersistedLedgerSurvivesRestartAcrossAttempts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.ledger.json")
	l, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.Reserve("run-aaa", 0.02, 128)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(id, 0.015, 100); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	// Restart: a reconstructed ledger must see the settled spend.
	l2, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if r := l2.Remaining(); r.MaxUSD > 0.0350001 || r.MaxCalls != 3 || r.MaxTokens != 412 {
		t.Fatalf("restart reset the budget: %+v", r)
	}
	// Cross-attempt exhaustion: the second attempt cannot exceed the remainder.
	id2, err := l2.Reserve("run-bbb", 0.03, 300)
	if err != nil {
		t.Fatal(err)
	}
	if err := l2.Settle(id2, 0.03, 300); err != nil {
		t.Fatal(err)
	}
	if _, err := l2.Reserve("run-bbb", 0.02, 128); err == nil {
		t.Fatal("reserve beyond the shared remainder allowed")
	}
	if err := l2.Close(); err != nil {
		t.Fatal(err)
	}
	// Closure persists across another reopen.
	l3, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if closed, _ := l3.Closed(); !closed {
		t.Fatal("exhaustion closure did not survive reopen")
	}
	if _, err := l3.Reserve("run-ccc", 0.001, 1); err == nil {
		t.Fatal("closed ledger accepted a new attempt after reopen")
	}
}

// A reservation left pending by a crash is an unknown billing outcome:
// its worst case stands and the experiment stops, across the restart.
func TestPersistedLedgerRecoversPendingAsUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.ledger.json")
	l, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Reserve("run-aaa", 0.02, 128); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil { // simulates process end releasing the lock
		t.Fatal(err)
	}
	// Crash without settling. Reopen must keep the worst case and stop.
	l2, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if closed, reason := l2.Closed(); !closed || reason == "" {
		t.Fatalf("pending reservation did not stop the experiment: %v %q", closed, reason)
	}
	if r := l2.Remaining(); r.MaxUSD > 0.0300001 {
		t.Fatalf("crashed reservation's worst case released: %+v", r)
	}
}

// Unknown-billing stop persists: another broker reopening the ledger cannot
// resume the experiment.
func TestPersistedUnknownStopSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.ledger.json")
	l, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := l.Reserve("run-aaa", 0.02, 128)
	if err := l.SettleUnknown(id); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l2, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l2.Reserve("run-bbb", 0.01, 64); err == nil {
		t.Fatal("unknown-billing stop was lifted by reopening")
	}
}

// Corrupt accounting state fails closed; it never silently resets spend.
func TestPersistedLedgerCorruptStateFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.ledger.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path); err == nil {
		t.Fatal("corrupt state opened a fresh budget")
	}
}

// Concurrent attempts against one persisted ledger never exceed the allowance.
func TestPersistedConcurrentAttemptsBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.ledger.json")
	l, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	won := atomic.Int64{}
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := l.Reserve(fmt.Sprintf("run-%03d", i), 0.02, 128); err == nil {
				won.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if won.Load() > 2 { // 4 calls bound, each reserve is 1 call but 0.02 usd of 0.05 -> 2 fit
		t.Fatalf("%d concurrent reservations exceeded the shared allowance", won.Load())
	}
}

// Two live handles on the same experiment never share the budget: the second
// opener fails closed instead of interleaving read-modify-write.
func TestPersistedLedgerSingleOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.ledger.json")
	l, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path); err == nil {
		t.Fatal("competing writer acquired the budget")
	}
}

// The granted bounds are immutable: reopening with widened (or any changed)
// bounds is refused, so a bigger allowance cannot be smuggled into the same
// experiment identity.
func TestPersistedLedgerRejectsChangedBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.ledger.json")
	l, err := OpenPersistedLedger("exp-test", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	wider := persistedBudget()
	wider.MaxUSD = 10
	if _, err := OpenPersistedLedger("exp-test", wider, time.Now(), path); err == nil {
		t.Fatal("widened bounds accepted for the same experiment")
	}
	if _, err := OpenPersistedLedger("exp-other", persistedBudget(), time.Now(), path); err == nil {
		t.Fatal("different identity attached to this budget file")
	}
}

func TestPersistedLedgerProcessOwnerAndCrashRecovery(t *testing.T) {
	if os.Getenv("KORIX_BUDGET_CHILD") == "1" {
		l, err := OpenPersistedLedger("exp-process", persistedBudget(), time.Now(), os.Getenv("KORIX_BUDGET_PATH"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = l.Reserve("attempt-child", .02, 128); err != nil {
			t.Fatal(err)
		}
		// Real process exit releases the OS lock, without Close or settlement.
		return
	}
	path := filepath.Join(t.TempDir(), "ledger.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestPersistedLedgerProcessOwnerAndCrashRecovery$")
	cmd.Env = append(os.Environ(), "KORIX_BUDGET_CHILD=1", "KORIX_BUDGET_PATH="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v %s", err, out)
	}
	l, err := OpenPersistedLedger("exp-process", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if closed, _ := l.Closed(); !closed {
		t.Fatal("crashed process's pending effect not stopped")
	}
	if _, err := l.Reserve("attempt-parent", .01, 1); err == nil {
		t.Fatal("restarted process renewed allowance")
	}
}

func TestPersistedReservationFieldsAndReleasedOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	l, err := OpenPersistedLedger("exp-fields", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.Reserve("attempt-first", .02, 128)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state ledgerState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	r := state.Pending[id]
	if r == nil || r.Attempt != "attempt-first" || r.USD != .02 || r.Tokens != 128 {
		t.Fatalf("reservation not serialized: %s", raw)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Reserve("attempt-stale", .001, 1); err == nil {
		t.Fatal("released handle spent")
	}
	if err := l.Settle(id, 0, 0); err == nil {
		t.Fatal("released handle overwrote state")
	}
}

func TestPersistedTimeBoundBeforeBillableReservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	l, err := OpenPersistedLedger("exp-time", persistedBudget(), time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.now = func() time.Time { return l.start.Add(601 * time.Second) }
	if _, err := l.Reserve("attempt-late", .001, 1); err == nil {
		t.Fatal("provider effect allowed after elapsed bound")
	}
}
