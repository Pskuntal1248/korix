package execution

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"strings"
	"time"
)

// RuntimeInventory is a safe current inventory projection, not prior cleanup.
type RuntimeInventory struct {
	Digest          string `json:"digest"`
	Containers      int    `json:"containers"`
	Networks        int    `json:"networks"`
	RetainedVolumes int    `json:"retained_volumes"`
}

func (s *Service) ReconcileRuntime(ctx context.Context, id, confirm string) (RuntimeInventory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var empty RuntimeInventory
	if s.active != "" || s.InspectRuntime == nil {
		return empty, ErrBusy
	}
	row, e := s.Store.Get(id)
	if e != nil {
		return empty, e
	}
	if row.State != "interrupted" {
		return empty, errors.New("only interrupted runs can be reconciled")
	}
	dir, e := s.Store.Directory(id)
	if e != nil {
		return empty, e
	}
	v, e := s.InspectRuntime(ctx, id, dir)
	if e != nil {
		return empty, e
	}
	if len(v.Digest) != 64 || strings.Trim(v.Digest, "0123456789abcdef") != "" || v.Containers < 0 || v.Networks < 0 || v.RetainedVolumes < 0 || v.Containers > 128 || v.Networks > 128 || v.RetainedVolumes > 128 {
		return empty, errors.New("invalid runtime inventory")
	}
	if confirm == "" {
		return v, nil
	}
	if confirm != v.Digest || v.Containers != 0 || v.Networks != 0 {
		return v, errors.New("current runtime absence confirmation required")
	}
	receipt := &runstore.RuntimeReconciliation{VerifiedAt: time.Now().UTC(), RetainedVolumes: v.RetainedVolumes}
	if _, e = s.Store.Append(id, "runtime.reconciled", receipt); e != nil {
		return v, e
	}
	if e = s.Store.Update(id, func(r *runstore.Record) error {
		if r.State != "interrupted" {
			return errors.New("run changed")
		}
		r.RuntimeReconciliation = receipt
		return nil
	}); e != nil {
		return v, e
	}
	return v, nil
}
