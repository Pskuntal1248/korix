// Package runstore keeps durable local run history. It never stores model keys,
// raw environment files, repository contents or command output.
package runstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"syscall"
	"time"
)

const Version = "korix/run-v1alpha1"

var idRE = regexp.MustCompile(`^run-[a-z0-9-]{8,80}$`)

type RuntimeReconciliation struct {
	VerifiedAt      time.Time `json:"verified_at"`
	RetainedVolumes int       `json:"retained_volumes"`
}
type Record struct {
	RuntimeReconciliation *RuntimeReconciliation `json:"runtime_reconciliation,omitempty"`
	RequestKey            string                 `json:"request_key,omitempty"`
	APIVersion            string                 `json:"api_version"`
	ID                    string                 `json:"run_id"`
	Experiment            string                 `json:"experiment_id"`
	State                 string                 `json:"state"`
	CreatedAt             time.Time              `json:"created_at"`
	UpdatedAt             time.Time              `json:"updated_at"`
	CancelRequested       bool                   `json:"cancel_requested"`
	Cleanup               string                 `json:"cleanup"`
	Result                json.RawMessage        `json:"result,omitempty"`
	MissingEvidence       []string               `json:"missing_evidence"`
}
type Event struct {
	APIVersion string          `json:"api_version"`
	RunID      string          `json:"run_id"`
	Seq        uint64          `json:"seq"`
	Type       string          `json:"type"`
	At         time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload,omitempty"`
}
type Store struct {
	root string
	mu   sync.Mutex
	lock *os.File
}

func Open(root string) (*Store, error) {
	abs, e := filepath.Abs(root)
	if e != nil {
		return nil, e
	}
	if e = os.MkdirAll(abs, 0700); e != nil {
		return nil, e
	}
	st, e := os.Lstat(abs)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("history root must be a real directory")
	}
	if e = os.Chmod(abs, 0700); e != nil {
		return nil, e
	}
	lock, e := os.OpenFile(filepath.Join(abs, ".owner.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		lock.Close()
		return nil, errors.New("history already owned by another service")
	}
	return &Store{root: abs, lock: lock}, nil
}
func (s *Store) Directory(id string) (string, error) {
	if !idRE.MatchString(id) {
		return "", errors.New("invalid run id")
	}
	return filepath.Join(s.root, id), nil
}
func atomicJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".write-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(append(b, '\n'))
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func (s *Store) Create(r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, e := s.Directory(r.ID)
	if e != nil {
		return e
	}
	if e = os.Mkdir(dir, 0700); e != nil {
		return e
	}
	r.APIVersion = Version
	r.State = "accepted"
	r.CreatedAt = time.Now().UTC()
	r.UpdatedAt = r.CreatedAt
	r.Cleanup = "pending"
	if r.MissingEvidence == nil {
		r.MissingEvidence = []string{}
	}
	return atomicJSON(filepath.Join(dir, "run.json"), r)
}
func (s *Store) get(id string) (Record, error) {
	var r Record
	dir, e := s.Directory(id)
	if e != nil {
		return r, e
	}
	st, e := os.Lstat(dir)
	if e != nil {
		return r, e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return r, errors.New("run directory must not be symlink")
	}
	b, e := os.ReadFile(filepath.Join(dir, "run.json"))
	if e != nil {
		return r, e
	}
	e = json.Unmarshal(b, &r)
	return r, e
}
func (s *Store) Get(id string) (Record, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.get(id) }
func (s *Store) Update(id string, fn func(*Record) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.get(id)
	if e != nil {
		return e
	}
	if e = fn(&r); e != nil {
		return e
	}
	if r.ID != id {
		return errors.New("immutable run id")
	}
	r.UpdatedAt = time.Now().UTC()
	dir, _ := s.Directory(id)
	return atomicJSON(filepath.Join(dir, "run.json"), r)
}
func (s *Store) List() ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, e := os.ReadDir(s.root)
	if e != nil {
		return nil, e
	}
	out := []Record{}
	for _, d := range entries {
		if !d.IsDir() || !idRE.MatchString(d.Name()) {
			continue
		}
		r, e := s.get(d.Name())
		if e != nil {
			return nil, fmt.Errorf("history %s: %w", d.Name(), e)
		}
		r.Result = nil
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}
func (s *Store) events(id string) ([]Event, error) {
	dir, e := s.Directory(id)
	if e != nil {
		return nil, e
	}
	f, e := os.Open(filepath.Join(dir, "events.jsonl"))
	if os.IsNotExist(e) {
		return []Event{}, nil
	}
	if e != nil {
		return nil, e
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	out := []Event{}
	for {
		var ev Event
		e = dec.Decode(&ev)
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, fmt.Errorf("event history corrupt or incomplete: %w", e)
		}
		if ev.RunID != id || ev.Seq != uint64(len(out)+1) {
			return nil, errors.New("event sequence invalid")
		}
		out = append(out, ev)
	}
	return out, nil
}
func (s *Store) Events(id string, after uint64) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, e := s.get(id); e != nil {
		return nil, e
	}
	all, e := s.events(id)
	if e != nil {
		return nil, e
	}
	if after > uint64(len(all)) {
		return nil, errors.New("event cursor ahead of history")
	}
	return all[after:], nil
}
func (s *Store) Append(id, typ string, payload any) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ev Event
	if _, e := s.get(id); e != nil {
		return ev, e
	}
	all, e := s.events(id)
	if e != nil {
		return ev, e
	}
	b, e := json.Marshal(payload)
	if e != nil {
		return ev, e
	}
	ev = Event{Version, id, uint64(len(all) + 1), typ, time.Now().UTC(), b}
	dir, _ := s.Directory(id)
	f, e := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return ev, e
	}
	raw, _ := json.Marshal(ev)
	_, e = f.Write(append(raw, '\n'))
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	return ev, e
}

// Recover does not assert teardown or resume an unknown external runtime. It
// preserves interrupted attempts and blocks automatic rerun until review.
func (s *Store) Recover() error {
	records, e := s.List()
	if e != nil {
		return e
	}
	for _, r := range records {
		if r.State == "accepted" || r.State == "running" || r.State == "cancelling" {
			if e = s.Update(r.ID, func(x *Record) error {
				x.State = "interrupted"
				x.Cleanup = "unknown"
				x.MissingEvidence = append(x.MissingEvidence, "process ended before terminal confirmation; external resources may remain")
				return nil
			}); e != nil {
				return e
			}
			if _, e = s.Append(r.ID, "run.interrupted", map[string]string{"cleanup": "unknown"}); e != nil {
				return e
			}
		}
	}
	return nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock == nil {
		return nil
	}
	e := syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
	ce := s.lock.Close()
	s.lock = nil
	if e != nil {
		return e
	}
	return ce
}

// Snapshot reads one record and its complete ordered events under one lock.
// It is a point-in-time view, not a claim that an active run has finished.
func (s *Store) Snapshot(id string) (Record, []Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.get(id)
	if e != nil {
		return r, nil, e
	}
	rows, e := s.events(id)
	return r, rows, e
}
