// Package ledger is an append-only record of run phases. Each phase writes a
// start and an end record as it happens, so a run that dies leaves a start
// with no end, which tells you which phase it died in. Both wall and
// monotonic time are recorded so a machine suspend is detectable. The idea
// comes from SREGym's phase ledger; this is an independent Go implementation.
package ledger

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Record is one line of the ledger.
type Record struct {
	Sample   int     `json:"sample,omitempty"`
	Requests int     `json:"requests,omitempty"`
	Failed   int     `json:"failed,omitempty"`
	Run      string  `json:"run"`
	Phase    string  `json:"phase"`
	Event    string  `json:"event"` // "start" or "end"
	Wall     string  `json:"wall"`
	MonoMS   int64   `json:"mono_ms"`
	Status   string  `json:"status,omitempty"`
	Class    string  `json:"class,omitempty"`
	Reason   string  `json:"reason,omitempty"`
	Secs     float64 `json:"seconds,omitempty"`
}

// Ledger writes records to a file, fsyncing each one.
type Ledger struct {
	mu       sync.Mutex
	f        *os.File
	run      string
	start    time.Time
	now      func() time.Time
	err      error
	observer func(Record) error
}

// Open creates or appends to the ledger at path.
func Open(path, run string) (*Ledger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Ledger{f: f, run: run, start: time.Now(), now: time.Now}, nil
}

// Close closes the file.
func (l *Ledger) Close() error { return l.f.Close() }

// Observe forwards durable phase records; callback failure prevents further work.
// Set before starting a run. Callback must not call back into this ledger.
func (l *Ledger) Observe(fn func(Record) error) { l.mu.Lock(); defer l.mu.Unlock(); l.observer = fn }

// Err reports the first persistence failure; evidence loss cannot become a pass.
func (l *Ledger) Err() error { l.mu.Lock(); defer l.mu.Unlock(); return l.err }

func (l *Ledger) write(r Record) (err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer func() {
		if err != nil && l.err == nil {
			l.err = err
		}
	}()
	if l.err != nil {
		return l.err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err := l.f.Write(append(b, '\n')); err != nil {
		return err
	}
	if err = l.f.Sync(); err != nil {
		return err
	}
	if l.observer != nil {
		return l.observer(r)
	}
	return nil
}

// Start records the beginning of a phase and returns a function that records
// its end. The end function is idempotent.
func (l *Ledger) Start(phase string) func(status, class, reason string) {
	t0 := l.now()
	_ = l.write(Record{Run: l.run, Phase: phase, Event: "start",
		Wall: t0.UTC().Format(time.RFC3339Nano), MonoMS: time.Since(l.start).Milliseconds()})
	var once sync.Once
	return func(status, class, reason string) {
		once.Do(func() {
			t1 := l.now()
			_ = l.write(Record{Run: l.run, Phase: phase, Event: "end",
				Wall: t1.UTC().Format(time.RFC3339Nano), MonoMS: time.Since(l.start).Milliseconds(),
				Status: status, Class: class, Reason: reason, Secs: t1.Sub(t0).Seconds()})
		})
	}
}

// Read parses a ledger file.
func Read(path string) ([]Record, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, line := range splitLines(b) {
		var r Record
		if err := json.Unmarshal(line, &r); err != nil {
			continue // a torn final line from a crash must not hide the rest
		}
		out = append(out, r)
	}
	return out, nil
}

// Unfinished returns phases that started and never ended.
func Unfinished(recs []Record) []string {
	open := map[string]bool{}
	var order []string
	for _, r := range recs {
		switch r.Event {
		case "start":
			open[r.Phase] = true
			order = append(order, r.Phase)
		case "end":
			delete(open, r.Phase)
		}
	}
	var out []string
	for _, p := range order {
		if open[p] {
			out = append(out, p)
			delete(open, p)
		}
	}
	return out
}

func splitLines(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			if i > start {
				out = append(out, b[start:i])
			}
			start = i + 1
		}
	}
	if start < len(b) {
		out = append(out, b[start:])
	}
	return out
}

// Sample durably records value-free workload observation, never a grade.
func (l *Ledger) Sample(sequence, requests, failed int, infra bool) error {
	status := "ok"
	if failed > 0 {
		status = "observed_failure"
	}
	if infra {
		status = "observer_error"
	}
	return l.write(Record{Run: l.run, Phase: "during-workload-sample", Event: "sample", Wall: l.now().UTC().Format(time.RFC3339Nano), MonoMS: time.Since(l.start).Milliseconds(), Sample: sequence, Requests: requests, Failed: failed, Status: status})
}

// StabilitySample records only independent outcome counts, not app data or labels.
func (l *Ledger) StabilitySample(sequence, checks, failed int) error {
	status := "ok"
	if failed > 0 {
		status = "regressed"
	}
	return l.write(Record{Run: l.run, Phase: "repair-stability-sample", Event: "sample", Wall: l.now().UTC().Format(time.RFC3339Nano), MonoMS: time.Since(l.start).Milliseconds(), Sample: sequence, Requests: checks, Failed: failed, Status: status})
}
