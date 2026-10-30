package localapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

func (s *Server) runtimeReconciliationRoute(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/v1/runs/") || !strings.HasSuffix(r.URL.Path, "/runtime-reconciliation") {
		return false
	}
	if r.Method != "GET" && r.Method != "POST" {
		fail(w, 405, "method_rejected", "GET or POST required")
		return true
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/runs/"), "/runtime-reconciliation")
	if id == "" || strings.Contains(id, "/") {
		fail(w, 404, "run_missing", "run unavailable")
		return true
	}
	if s.Service == nil {
		fail(w, 422, "runtime_unavailable", "runtime service not configured")
		return true
	}
	confirm := ""
	if r.Method == "POST" {
		var in struct {
			Confirm string `json:"confirm_digest"`
		}
		d := json.NewDecoder(io.LimitReader(r.Body, 4097))
		d.DisallowUnknownFields()
		var extra any
		if d.Decode(&in) != nil || d.Decode(&extra) != io.EOF || len(in.Confirm) != 64 {
			fail(w, 400, "invalid_confirmation", "exact current inventory digest required")
			return true
		}
		confirm = in.Confirm
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	v, e := s.Service.ReconcileRuntime(ctx, id, confirm)
	if e != nil {
		fail(w, 409, "runtime_unreconciled", "interrupted run runtime unavailable, active, changed or not absent; inspect locally without automatic deletion")
		return true
	}
	write(w, 200, map[string]any{"inventory": v, "confirmed": confirm != "", "caveat": "Current selected runtime absence only. Interrupted state, original cleanup and verdict unchanged; retained volumes are not verified data. No deletion, agent resume or write retry. New starts recheck absence."})
	return true
}
