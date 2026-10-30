package experiment

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAttemptClaimSurvivesRestartWithZeroProviderCalls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	budget := persistedBudget()
	l, err := OpenPersistedLedger("exp", budget, time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.BeginAttempt("exp-a001"); err != nil {
		t.Fatal(err)
	}
	if err = l.BeginAttempt("exp-a001"); err == nil {
		t.Fatal("same-process reuse")
	}
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	l, err = OpenPersistedLedger("exp", budget, time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err = l.BeginAttempt("exp-a001"); err == nil {
		t.Fatal("restart reused zero-call attempt")
	}
	if err = l.BeginAttempt("exp-a002"); err != nil {
		t.Fatal(err)
	}
	if l.Remaining().MaxCalls != budget.MaxCalls {
		t.Fatal("attempt claim fabricated model usage")
	}
}

func TestResetCommitmentCannotChangeAcrossRestartOrBindAfterEffects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	budget := persistedBudget()
	l, err := OpenPersistedLedger("exp", budget, time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	if err = l.BindResetDigest(hash); err != nil {
		t.Fatal(err)
	}
	l.Close()
	l, err = OpenPersistedLedger("exp", budget, time.Now(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err = l.BindResetDigest(hash); err != nil {
		t.Fatal(err)
	}
	if err = l.BindResetDigest(strings.Repeat("b", 64)); err == nil {
		t.Fatal("baseline identity changed")
	}
	other, err := OpenLedger(budget, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = other.Step(); err != nil {
		t.Fatal(err)
	}
	if err = other.BindResetDigest(hash); err == nil {
		t.Fatal("late contract blessed prior effects")
	}
}
