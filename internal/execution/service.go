// Package execution owns local run lifecycle and durable history independently
// of HTTP or GUI. It does not execute shell commands or accept raw credentials.
package execution

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var ErrBusy = errors.New("runtime occupied by another active run")
var ErrNotActive = errors.New("run is not active")

type Emit func(string, any) error
type Execute func(context.Context, string, string, Emit) (json.RawMessage, error)
type Service struct {
	InspectRuntime func(context.Context, string, string) (RuntimeInventory, error)
	Store          *runstore.Store
	mu             sync.Mutex
	active         string
	cancel         context.CancelFunc
	done           chan struct{}
	keys           map[string]string
}

func New(s *runstore.Store) (*Service, error) {
	if e := s.Recover(); e != nil {
		return nil, e
	}
	svc := &Service{Store: s, keys: map[string]string{}}
	rows, e := s.List()
	if e != nil {
		return nil, e
	}
	for _, r := range rows {
		if r.RequestKey != "" {
			svc.keys[r.RequestKey] = r.ID
		}
	}
	return svc, nil
}
func (s *Service) Start(experiment, key string, fn Execute) (runstore.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		return runstore.Record{}, errors.New("executor required")
	}
	if experiment == "" || key == "" || len(key) > 128 {
		return runstore.Record{}, errors.New("experiment and bounded idempotency key required")
	}
	keyBytes := sha256.Sum256([]byte(key))
	key = hex.EncodeToString(keyBytes[:])
	if id := s.keys[key]; id != "" {
		r, e := s.Store.Get(id)
		if e == nil && r.Experiment != experiment {
			return r, errors.New("idempotency key belongs to another experiment")
		}
		return r, e
	}
	rows, readErr := s.Store.List()
	if readErr != nil {
		return runstore.Record{}, readErr
	}
	for _, r := range rows {
		if r.State == "interrupted" {
			if r.RuntimeReconciliation == nil || s.InspectRuntime == nil {
				return runstore.Record{}, ErrBusy
			}
			dir, e := s.Store.Directory(r.ID)
			if e != nil {
				return runstore.Record{}, ErrBusy
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			v, e := s.InspectRuntime(ctx, r.ID, dir)
			cancel()
			if e != nil || v.Containers != 0 || v.Networks != 0 {
				return runstore.Record{}, ErrBusy
			}
		} else if r.State == "accepted" || r.State == "running" || r.State == "cancelling" {
			return runstore.Record{}, ErrBusy
		}
	}
	if s.active != "" {
		return runstore.Record{}, ErrBusy
	}
	buf := make([]byte, 16)
	if _, e := rand.Read(buf); e != nil {
		return runstore.Record{}, e
	}
	id := "run-" + hex.EncodeToString(buf)
	if e := s.Store.Create(runstore.Record{ID: id, Experiment: experiment, RequestKey: key, MissingEvidence: []string{"full source/image/dataset fingerprint", "complete tool-output capture", "provider cost evidence absent for runs without model_usage; reported cost is not an invoice"}}); e != nil {
		return runstore.Record{}, e
	}
	if _, e := s.Store.Append(id, "run.accepted", nil); e != nil {
		return runstore.Record{}, e
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.active = id
	s.cancel = cancel
	s.done = make(chan struct{})
	s.keys[key] = id
	go s.work(ctx, id, fn)
	return s.Store.Get(id)
}
func (s *Service) work(ctx context.Context, id string, fn Execute) {
	defer func() {
		if recover() != nil {
			_ = s.Store.Update(id, func(r *runstore.Record) error {
				r.State = "interrupted"
				r.Cleanup = "unknown"
				r.MissingEvidence = append(r.MissingEvidence, "executor stopped unexpectedly; cleanup unknown")
				return nil
			})
		}
		s.mu.Lock()
		s.active = ""
		s.cancel = nil
		close(s.done)
		s.mu.Unlock()
	}()
	cleanup := "unknown"
	emit := func(typ string, p any) error {
		_, e := s.Store.Append(id, typ, p)
		if e == nil && typ == "phase.ended" {
			b, _ := json.Marshal(p)
			var phase struct{ Phase, Status string }
			if json.Unmarshal(b, &phase) == nil && phase.Phase == "teardown" {
				cleanup = "failed"
				if phase.Status == "ok" {
					cleanup = "complete"
				}
			}
		}
		return e
	}
	if e := s.Store.Update(id, func(r *runstore.Record) error {
		if !r.CancelRequested {
			r.State = "running"
		}
		return nil
	}); e != nil {
		return
	}
	if e := emit("run.started", nil); e != nil {
		return
	}
	dir, _ := s.Store.Directory(id)
	result, e := fn(ctx, id, dir, emit)
	// Results are passed as JSON from the existing engine. Never substitute a
	// missing result with a successful status based on process exit alone.
	var summary struct {
		Passed, Scored bool
		CleanupError   string `json:"cleanup_error"`
	}
	state := "unscored"
	missing := false
	if len(result) > 0 && json.Unmarshal(result, &summary) == nil {
		if summary.CleanupError != "" {
			cleanup = "failed"
		}
		if summary.Scored {
			state = "failed"
			if summary.Passed {
				state = "passed"
			}
		}
	} else {
		missing = true
		result = nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		state = "cancelled"
	}
	if (e != nil || cleanup != "complete") && state == "passed" {
		state = "unscored"
	}
	if eventErr := emit("result.ready", map[string]string{"state": state, "cleanup": cleanup}); eventErr != nil {
		state = "unscored"
		missing = true
	}
	if eventErr := emit("run.finished", map[string]string{"state": state}); eventErr != nil {
		state = "unscored"
		missing = true
	}
	_ = s.Store.Update(id, func(r *runstore.Record) error {
		r.State = state
		r.Cleanup = cleanup
		r.Result = result
		if missing {
			r.MissingEvidence = append(r.MissingEvidence, "engine/evidence record unavailable or incomplete; inspect private artifacts")
		}
		return nil
	})

}
func (s *Service) Cancel(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != s.active || s.cancel == nil {
		return ErrNotActive
	}
	if e := s.Store.Update(id, func(r *runstore.Record) error {
		if r.State != "accepted" && r.State != "running" && r.State != "cancelling" {
			return ErrNotActive
		}
		r.CancelRequested = true
		r.State = "cancelling"
		return nil
	}); e != nil {
		return e
	}
	if _, e := s.Store.Append(id, "cancel.requested", nil); e != nil {
		return e
	}
	s.cancel()
	return nil
}
func (s *Service) Wait(ctx context.Context) error {
	s.mu.Lock()
	done := s.done
	active := s.active
	s.mu.Unlock()
	if active == "" {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *Service) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	id := s.active
	s.mu.Unlock()
	if id != "" {
		if e := s.Cancel(id); e != nil && !errors.Is(e, ErrNotActive) {
			return e
		}
	}
	return s.Wait(ctx)
}

// ResultFile reads only the engine result at its assigned directory.
func ResultFile(dir string) (json.RawMessage, error) {
	b, e := os.ReadFile(filepath.Join(dir, "result.json"))
	if e != nil {
		return nil, e
	}
	if !json.Valid(b) {
		return nil, fmt.Errorf("engine result is invalid JSON")
	}
	var result map[string]json.RawMessage
	if e = json.Unmarshal(b, &result); e != nil || result == nil {
		return nil, errors.New("engine result must be object")
	}
	if usage, e := os.ReadFile(filepath.Join(dir, "model-usage.json")); e == nil {
		var u llmbroker.Usage
		if e = json.Unmarshal(usage, &u); e != nil {
			return nil, e
		}
		result["model_usage"], _ = json.Marshal(u)
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	if f, e := os.Open(filepath.Join(dir, "tool-actions.jsonl")); e == nil {
		defer f.Close()
		actions := []gateway.Action{}
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			var a gateway.Action
			if e = json.Unmarshal(scan.Bytes(), &a); e != nil {
				return nil, e
			}
			actions = append(actions, a)
			if len(actions) > 10000 {
				return nil, errors.New("action evidence exceeds limit")
			}
		}
		if e = scan.Err(); e != nil {
			return nil, e
		}
		result["tool_actions"], _ = json.Marshal(actions)
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	return json.Marshal(result)
}
