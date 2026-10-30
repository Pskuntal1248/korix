// Package experiment implements aggregate experiment budget accounting.
// One user approval covers a whole experiment: an aggregate allowance of USD,
// calls, tokens and steps/time. Every model call, retry, capability probe and
// repair iteration charges the same allowance. Distinct attempt IDs namespace
// each iteration; iterations never share artifacts.
//
// Conservative rule: an effect whose billing outcome is unknown (timeout,
// ambiguous 429, missing usage) STOPS the experiment and settles; it never
// merely reserves and continues. Retries always consume allowance; a "maybe
// free" retry is charged until provider evidence says otherwise.
package experiment

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/Pskuntal1248/korix/internal/filelock"
)

// Budget is the approved aggregate allowance for one experiment. All limits
// must be finite and positive; the zero value is invalid.
type Budget struct {
	MaxUSD     float64 `json:"max_usd"`
	MaxCalls   int     `json:"max_calls"`
	MaxTokens  int     `json:"max_tokens"`
	MaxSteps   int     `json:"max_steps"`
	MaxSeconds int     `json:"max_seconds"`
}

func (b Budget) valid() error {
	fin := func(f float64) bool { return f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0) }
	if !fin(b.MaxUSD) || b.MaxCalls < 1 || b.MaxTokens < 1 || b.MaxSteps < 1 || b.MaxSeconds < 1 {
		return errors.New("experiment budget needs finite positive usd/calls/tokens/steps/seconds")
	}
	return nil
}

var attemptID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func finiteNonNeg(f float64) bool { return f >= 0 && !math.IsNaN(f) && !math.IsInf(f, 0) }

// Ledger tracks reserved and settled usage for one experiment. It is the only
// writer of spending state; callers never adjust totals directly. Safe for
// concurrent use by the broker and gateway.
type Ledger struct {
	mu       sync.Mutex
	budget   Budget
	start    time.Time
	now      func() time.Time
	usd      float64 // settled + outstanding worst-case reserves
	calls    int
	tokens   int
	steps    int
	seq      int
	pending  map[int]*reservation
	started  map[string]bool
	attempts map[string]int
	closed   bool
	reason   string
	contract string   // immutable reset contract commitment, when attached
	identity string   // stable experiment identity (persisted ledgers)
	path     string   // durable state file; empty = in-memory only
	lock     *os.File // single-owner advisory lock for the durable file
	disposed bool     // a released owner must never write again
}

type reservation struct {
	Attempt string  `json:"attempt"`
	USD     float64 `json:"usd"`
	Tokens  int     `json:"tokens"`
}

func OpenLedger(b Budget, start time.Time) (*Ledger, error) {
	if e := b.valid(); e != nil {
		return nil, e
	}
	return &Ledger{budget: b, start: start.UTC(), now: func() time.Time { return time.Now().UTC() }, pending: map[int]*reservation{}, attempts: map[string]int{}, started: map[string]bool{}}, nil
}

// ledgerState is the durable form of a ledger. It is written atomically
// after every mutation so a process restart or a reconstructed broker can
// never reset or lose accounted spend.
type ledgerState struct {
	Contract string               `json:"reset_contract_sha256,omitempty"`
	Identity string               `json:"identity"` // stable experiment identity; must match on reopen
	Budget   Budget               `json:"budget"`   // immutable granted bounds; any change is refused
	Start    time.Time            `json:"start"`
	USD      float64              `json:"usd"`
	Calls    int                  `json:"calls"`
	Tokens   int                  `json:"tokens"`
	Steps    int                  `json:"steps"`
	Seq      int                  `json:"seq"`
	Started  map[string]bool      `json:"started_attempts,omitempty"`
	Attempts map[string]int       `json:"attempts"`
	Pending  map[int]*reservation `json:"pending"`
	Closed   bool                 `json:"closed"`
	Reason   string               `json:"reason"`
}

// OpenPersistedLedger opens the aggregate ledger for one experiment at a
// durable path keyed by the stable experiment identity. Existing state is
// reloaded: accounted spend, exhaustion and closure all survive restarts, so
// a reconstructed broker or a retried run attaches to the SAME budget instead
// of receiving a fresh one. A reservation left pending by a crash is an
// unknown billing outcome: its worst case stands (it is already accounted)
// and the experiment stays stopped. A missing file starts a fresh ledger;
// a corrupt or unreadable one is an error - accounting is never reset silently.
func OpenPersistedLedger(identity string, b Budget, now time.Time, path string) (*Ledger, error) {
	if !attemptID.MatchString(identity) {
		return nil, errors.New("invalid experiment identity")
	}
	l, err := OpenLedger(b, now)
	if err != nil {
		return nil, err
	}
	l.identity, l.budget = identity, b
	l.path = path
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("experiment budget storage unavailable: %w", err)
	}
	// Single-owner lock: a second handle or process for the same experiment
	// must never interleave read-modify-write on the durable state. A live
	// competitor fails closed here; a dead one releases with its process.
	lock, err := filelock.OpenLocked(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("experiment budget has a competing writer; refusing: %w", err)
	}
	l.lock = lock
	var raw []byte
	stateFile, err := filelock.OpenValidated(path, os.O_RDONLY, 0)
	if err == nil {
		raw, err = io.ReadAll(io.LimitReader(stateFile, 1<<20))
		_ = stateFile.Close()
	}
	if errors.Is(err, os.ErrNotExist) {
		if err := l.persistLocked(); err != nil {
			_ = filelock.Unlock(lock)
			return nil, err
		}
		return l, nil
	}
	if err != nil {
		_ = filelock.Unlock(lock)
		return nil, fmt.Errorf("experiment budget state unreadable: %w", err)
	}
	var st ledgerState
	if err := json.Unmarshal(raw, &st); err != nil {
		_ = filelock.Unlock(lock)
		return nil, fmt.Errorf("experiment budget state corrupt: %w", err)
	}
	if st.Identity != identity {
		_ = filelock.Unlock(lock)
		return nil, errors.New("experiment budget identity mismatch; refusing to attach")
	}
	if st.Budget != b {
		_ = filelock.Unlock(lock)
		return nil, errors.New("experiment budget bounds changed for the same identity; refusing")
	}
	if st.Start.IsZero() || st.Start.After(now) || st.USD < 0 || st.Calls < 0 || st.Tokens < 0 || st.Steps < 0 || st.Seq < 0 || math.IsNaN(st.USD) || math.IsInf(st.USD, 0) {
		_ = filelock.Unlock(lock)
		return nil, errors.New("experiment budget state invalid")
	}
	sumUSD, sumTokens := 0.0, 0
	for id, r := range st.Pending {
		if id < 1 || id > st.Seq || r == nil || !attemptID.MatchString(r.Attempt) || !finiteNonNeg(r.USD) || r.USD == 0 || r.Tokens < 1 {
			_ = filelock.Unlock(lock)
			return nil, errors.New("invalid pending reservation")
		}
		sumUSD += r.USD
		if r.Tokens > st.Tokens-sumTokens {
			_ = filelock.Unlock(lock)
			return nil, errors.New("pending token accounting inconsistent")
		}
		sumTokens += r.Tokens
	}
	if sumUSD > st.USD+1e-12 || st.Seq < st.Calls || len(st.Pending) > st.Calls {
		_ = filelock.Unlock(lock)
		return nil, errors.New("budget accounting inconsistent")
	}
	if st.Contract != "" && !digestRE.MatchString(st.Contract) {
		_ = filelock.Unlock(lock)
		return nil, errors.New("invalid reset contract commitment")
	}
	l.contract = st.Contract
	l.start = st.Start
	l.usd, l.calls, l.tokens, l.steps, l.seq = st.USD, st.Calls, st.Tokens, st.Steps, st.Seq
	l.started = st.Started
	if l.started == nil {
		l.started = map[string]bool{}
	}
	for id, started := range l.started {
		if !attemptID.MatchString(id) || !started {
			_ = filelock.Unlock(lock)
			return nil, errors.New("invalid started attempt identity")
		}
	}
	l.attempts = st.Attempts
	if l.attempts == nil {
		l.attempts = map[string]int{}
	}
	l.pending = st.Pending
	if l.pending == nil {
		l.pending = map[int]*reservation{}
	}
	l.closed, l.reason = st.Closed, st.Reason
	if len(l.pending) > 0 && !l.closed {
		l.closed = true
		l.reason = "recovered an unresolved committed effect; worst case reserved, experiment stopped"
		if err := l.persistLocked(); err != nil {
			_ = filelock.Unlock(lock)
			return nil, err
		}
	}
	return l, nil
}

// Close releases the experiment's single-owner lock. The durable state file
// itself is never deleted: it is the accounting record.
func (l *Ledger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.disposed = true
	if l.lock == nil {
		return nil
	}
	err := filelock.Unlock(l.lock)
	l.lock = nil
	return err
}

// persistLocked writes the durable state atomically. The caller holds l.mu.
// A persistence failure closes the ledger: unrecorded accounting is unsafe.
func (l *Ledger) persistLocked() error {
	if l.path == "" {
		return nil
	}
	st := ledgerState{Contract: l.contract, Identity: l.identity, Budget: l.budget, Start: l.start, USD: l.usd, Calls: l.calls, Tokens: l.tokens, Steps: l.steps, Seq: l.seq,
		Started: l.started, Attempts: l.attempts, Pending: l.pending, Closed: l.closed, Reason: l.reason}
	b, err := json.Marshal(st)
	if err != nil {
		l.closed = true
		l.reason = "budget state persistence unavailable"
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(l.path), ".budget-*")
	if err != nil {
		l.closed = true
		l.reason = "budget persistence unavailable"
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err == nil {
		err = os.Rename(tmp, l.path)
	}
	if err == nil {
		d, de := os.Open(filepath.Dir(l.path))
		if de == nil {
			de = d.Sync()
			_ = d.Close()
		}
		err = de
	}
	if err != nil {
		l.closed = true
		l.reason = "budget persistence unavailable"
		return err
	}
	return nil
}

// Remaining reports the unreserved allowance. USD remaining is after
// worst-case reserves, so it is a lower bound, never an optimistic estimate.
func (l *Ledger) Remaining() Budget {
	l.mu.Lock()
	defer l.mu.Unlock()
	return Budget{MaxUSD: l.budget.MaxUSD - l.usd, MaxCalls: l.budget.MaxCalls - l.calls, MaxTokens: l.budget.MaxTokens - l.tokens, MaxSteps: l.budget.MaxSteps - l.steps, MaxSeconds: l.budget.MaxSeconds - l.elapsed()}
}

func (l *Ledger) elapsed() int {
	d := int(l.now().Sub(l.start).Seconds())
	if d < 0 {
		return 0
	}
	return d
}

// Reserve charges the worst case for one billable effect before it is issued
// and returns the reservation identity used to settle exactly once. worstUSD
// must cover the effect at granted prices (max tokens). It fails closed: when
// the remaining allowance cannot cover the worst case, the effect is refused
// and the ledger closes.
func (l *Ledger) Reserve(attempt string, worstUSD float64, tokens int) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.disposed {
		return 0, fmt.Errorf("experiment budget closed: %s", l.reason)
	}
	if !attemptID.MatchString(attempt) {
		return 0, errors.New("invalid attempt identity")
	}
	if !(worstUSD > 0) || math.IsNaN(worstUSD) || math.IsInf(worstUSD, 0) || tokens < 1 {
		return 0, errors.New("reserve needs finite positive worst-case usd and tokens")
	}
	if l.budget.MaxCalls-l.calls < 1 || l.budget.MaxTokens-l.tokens < tokens || l.budget.MaxUSD-l.usd < worstUSD || l.budget.MaxSteps-l.steps < 1 || l.budget.MaxSeconds-l.elapsed() < 1 {
		l.closed = true
		l.reason = "aggregate allowance exhausted"
		_ = l.persistLocked()
		return 0, errors.New("experiment budget exhausted before effect; stopping")
	}
	l.seq++
	l.usd += worstUSD
	l.calls++
	l.tokens += tokens
	l.steps++
	l.pending[l.seq] = &reservation{Attempt: attempt, USD: worstUSD, Tokens: tokens}
	l.attempts[attempt]++
	if err := l.persistLocked(); err != nil {
		return 0, err
	}
	return l.seq, nil
}

// Settle replaces one outstanding reservation with provider-confirmed usage.
// Confirmed values must be finite and non-negative; values above the reserve
// record the overage and stop the experiment. A reservation settles exactly
// once; a second settle or an unknown identity is an error.
func (l *Ledger) Settle(id int, confirmedUSD float64, confirmedTokens int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.disposed {
		return errors.New("experiment budget owner released")
	}
	r, ok := l.pending[id]
	if !ok {
		return errors.New("reservation unknown or already settled")
	}
	if !finiteNonNeg(confirmedUSD) || confirmedTokens < 0 {
		return errors.New("confirmed usage must be finite and non-negative")
	}
	if confirmedUSD > r.USD || confirmedTokens > r.Tokens {
		// The bound was wrong. Record the confirmed overage and STOP all
		// brokers rather than under-accounting it and permitting more spend.
		delete(l.pending, id)
		l.usd += math.Max(0, confirmedUSD-r.USD)
		if confirmedTokens > r.Tokens {
			l.tokens += confirmedTokens - r.Tokens
		}
		l.closed = true
		l.reason = "confirmed usage exceeded reservation; experiment stopped"
		_ = l.persistLocked()
		return errors.New(l.reason)
	}
	delete(l.pending, id)
	if confirmedUSD < r.USD {
		l.usd -= r.USD - confirmedUSD
	}
	if confirmedTokens < r.Tokens {
		l.tokens -= r.Tokens - confirmedTokens
	}
	return l.persistLocked()
}

// SettleUnknown stops the experiment: the billing outcome of this effect is
// unknown (timeout, ambiguous 429, missing usage), so its worst-case reserve
// stands and the ledger closes. The caller must not issue further effects.
func (l *Ledger) SettleUnknown(id int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.disposed {
		return errors.New("experiment budget owner released")
	}
	r, ok := l.pending[id]
	if !ok {
		return errors.New("reservation unknown or already settled")
	}
	delete(l.pending, id)
	l.closed = true
	l.reason = "billing outcome unknown for a committed effect; worst case reserved, experiment stopped"
	_ = r
	return l.persistLocked()
}

// Step records a non-billable engine step (fault injection, reset, check)
// against the step/time bounds only.
func (l *Ledger) Step() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.disposed {
		return fmt.Errorf("experiment budget closed: %s", l.reason)
	}
	if l.budget.MaxSteps-l.steps < 1 || l.budget.MaxSeconds-l.elapsed() < 1 {
		l.closed = true
		l.reason = "step/time bound reached"
		_ = l.persistLocked()
		return errors.New("experiment step/time bound reached; stopping")
	}
	l.steps++
	return l.persistLocked()
}

// Closed reports whether the experiment must stop, with the reason.
func (l *Ledger) Closed() (bool, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed, l.reason
}
