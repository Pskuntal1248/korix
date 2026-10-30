package experiment

import (
	"errors"
	"fmt"
)

// BeginAttempt claims a namespace before any factory/reset effect. A restart
// cannot reuse its identity even when the earlier attempt made zero model calls.
// This is deliberately not automatic resumption: uncertain prior runtime and
// evidence state require a separate recovery policy before more work is allowed.
func (l *Ledger) BeginAttempt(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.disposed {
		return fmt.Errorf("experiment budget closed: %s", l.reason)
	}
	if !attemptID.MatchString(id) {
		return errors.New("invalid attempt identity")
	}
	if l.started[id] || l.attempts[id] > 0 {
		return errors.New("attempt identity already consumed; automatic restart/resumption refused")
	}
	if l.budget.MaxSteps-l.steps < 1 || l.budget.MaxSeconds-l.elapsed() < 1 {
		return errors.New("attempt cannot start beyond aggregate step/time bound")
	}
	l.started[id] = true
	return l.persistLocked()
}

// BindResetDigest makes baseline identity immutable across ledger reopen. It
// must precede attempt claims and provider effects; a late initial binding
// cannot retroactively bless already-started work. The caller obtains the
// digest from a fully validated private controller ResetContract.
func (l *Ledger) BindResetDigest(digest string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.disposed {
		return errors.New("released/closed experiment cannot bind reset")
	}
	if !digestRE.MatchString(digest) {
		return errors.New("exact reset contract digest required")
	}
	if l.contract != "" {
		if l.contract != digest {
			return errors.New("reset contract changed for the same experiment")
		}
		return nil
	}
	if len(l.started) != 0 || l.calls != 0 || l.steps != 0 {
		return errors.New("reset contract must bind before effects")
	}
	l.contract = digest
	return l.persistLocked()
}
