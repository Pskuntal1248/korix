// Package localapi exposes authenticated owner-local control only. It is NOT a
// public multi-user build/upload service. Routes derive from one contract list.
package localapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/modelcatalog"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Route struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Implemented bool   `json:"implemented"`
}

var Routes = []Route{{"GET", "/v1/runs/{id}/actions", true}, {"GET", "/v1/runs/{id}/runtime-reconciliation", true}, {"POST", "/v1/runs/{id}/runtime-reconciliation", true}, {"POST", "/v1/project-plan", true}, {"POST", "/v1/source-plan", true}, {"GET", "/v1/onboarding/schema", true}, {"GET", "/v1/projects", true}, {"GET", "/v1/projects/{id}/discovery", true}, {"POST", "/v1/onboarding", true}, {"GET", "/v1/providers", true}, {"GET", "/v1/models", true}, {"GET", "/v1/credential-contract", true}, {"GET", "/v1/capabilities", true}, {"GET", "/v1/experiments", true}, {"POST", "/v1/runs", true}, {"GET", "/v1/runs", true}, {"GET", "/v1/runs/{id}", true}, {"POST", "/v1/runs/{id}/cancel", true}, {"GET", "/v1/runs/{id}/events", true}, {"GET", "/v1/runs/{id}/result", true}, {"GET", "/v1/runs/{id}/export", true}}

type StartRequest struct {
	ExperimentID string `json:"experiment_id"`
}
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}
type Experiment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Mode      string `json:"mode"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}
type Server struct {
	registryMu            sync.RWMutex
	OperatorModelApproval bool
	Onboarding            *Onboarding
	Catalog               *modelcatalog.Cache
	Service               *execution.Service
	Token                 string
	Host                  string
	Origin                string
	Experiments           []Experiment
	Execute               map[string]execution.Execute
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, code, msg string) {
	write(w, status, Error{code, msg, false})
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Host and Origin are checked in addition to bearer auth: no permissive CORS,
	// cookie credentials, URL tokens, path-based host-file access or public bind.
	if s.Host == "" || r.Host != s.Host {
		fail(w, 403, "host_rejected", "invalid local API host")
		return
	}
	allowedOrigin := s.Origin
	if allowedOrigin == "" {
		allowedOrigin = "http://" + s.Host
	}
	if o := r.Header.Get("Origin"); o != "" && o != allowedOrigin {
		fail(w, 403, "origin_rejected", "origin not allowed")
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o == allowedOrigin {
		w.Header().Set("Access-Control-Allow-Origin", o)
		w.Header().Set("Vary", "Origin")
		if r.Method == "OPTIONS" {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, Last-Event-ID")
			w.WriteHeader(204)
			return
		}
	}
	if serveTestingUI(w, r) {
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || s.Token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) != 1 {
		fail(w, 401, "unauthorized", "local bearer authorization required")
		return
	}
	if s.runtimeReconciliationRoute(w, r) {
		return
	}
	if s.onboardRoute(w, r) {
		return
	}
	if r.URL.Path == "/v1/providers" && r.Method == "GET" {
		write(w, 200, modelcatalog.Providers())
		return
	}
	if r.URL.Path == "/v1/credential-contract" && r.Method == "GET" {
		write(w, 200, modelcatalog.Contract())
		return
	}
	if r.URL.Path == "/v1/models" && r.Method == "GET" {
		for k, v := range r.URL.Query() {
			if len(v) != 1 {
				fail(w, 400, "invalid_catalog_query", "duplicate catalog filter")
				return
			}
			if k != "provider" && k != "q" && k != "candidates_only" {
				fail(w, 400, "invalid_catalog_query", "unknown catalog filter")
				return
			}
		}
		if r.URL.Query().Get("provider") != "openrouter" {
			fail(w, 422, "provider_unavailable", "only OpenRouter public catalog discovery is enabled")
			return
		}
		if s.Catalog == nil {
			fail(w, 503, "catalog_unavailable", "catalog not configured")
			return
		}
		only := r.URL.Query().Get("candidates_only")
		if only != "" && only != "true" && only != "false" {
			fail(w, 400, "invalid_catalog_query", "candidates_only must be boolean")
			return
		}
		result, e := s.Catalog.Get(r.Context(), r.URL.Query().Get("q"), only == "true")
		if e != nil {
			fail(w, 503, "catalog_unavailable", "current public catalog could not be verified")
			return
		}
		write(w, 200, result)
		return
	}

	if r.URL.Path == "/v1/capabilities" && r.Method == "GET" {
		write(w, 200, map[string]any{"api_version": "korix/local-api-v1alpha1", "routes": Routes, "public_hosting": false, "project_upload": false, "owned_project_onboarding": s.Onboarding != nil, "automatic_import": false, "benchmark": false, "provider_model_catalog": true, "credential_input": false, "paid_model_execution": s.OperatorModelApproval, "browser_model_configuration": false, "complete_tool_output_history": false})
		return
	}
	if r.URL.Path == "/v1/experiments" && r.Method == "GET" {
		s.registryMu.RLock()
		rows := append([]Experiment{}, s.Experiments...)
		s.registryMu.RUnlock()
		write(w, 200, rows)
		return
	}
	if r.URL.Path == "/v1/runs" {
		if r.Method == "GET" {
			rows, e := s.Service.Store.List()
			if e != nil {
				fail(w, 500, "history_unavailable", "history could not be read")
				return
			}
			for i := range rows {
				rows[i] = safeRecord(rows[i])
			}
			write(w, 200, rows)
			return
		}
		if r.Method == "POST" {
			var input StartRequest
			dec := json.NewDecoder(io.LimitReader(r.Body, 65537))
			dec.DisallowUnknownFields()
			if e := dec.Decode(&input); e != nil {
				fail(w, 400, "invalid_request", "expected experiment_id only")
				return
			}
			var extra any
			if dec.Decode(&extra) != io.EOF {
				fail(w, 400, "invalid_request", "one JSON object required")
				return
			}
			s.registryMu.RLock()
			fn := s.Execute[input.ExperimentID]
			s.registryMu.RUnlock()
			if fn == nil {
				fail(w, 422, "unsupported_experiment", "experiment is not available")
				return
			}
			key := r.Header.Get("Idempotency-Key")
			if key == "" {
				fail(w, 400, "idempotency_required", "Idempotency-Key header required")
				return
			}
			row, e := s.Service.Start(input.ExperimentID, key, fn)
			if e != nil {
				if errors.Is(e, execution.ErrBusy) {
					fail(w, 409, "runtime_busy", "another run is active")
				} else {
					fail(w, 400, "start_rejected", e.Error())
				}
				return
			}
			row = safeRecord(row)
			write(w, 202, row)
			return
		}
	}
	if !strings.HasPrefix(r.URL.Path, "/v1/runs/") {
		fail(w, 404, "not_found", "route not found")
		return
	}
	tail := strings.TrimPrefix(r.URL.Path, "/v1/runs/")
	parts := strings.Split(tail, "/")
	if len(parts) > 2 || parts[0] == "" {
		fail(w, 404, "not_found", "route not found")
		return
	}
	id := parts[0]
	row, e := s.Service.Store.Get(id)
	if e != nil {
		fail(w, 404, "run_not_found", "run not found")
		return
	}
	row = safeRecord(row)
	if len(parts) == 1 && r.Method == "GET" {
		write(w, 200, row)
		return
	}
	if len(parts) == 2 {
		switch parts[1] {
		case "actions":
			if r.Method == "GET" {
				s.actions(w, r, id)
				return
			}
		case "cancel":
			if r.Method == "POST" {
				if e = s.Service.Cancel(id); e != nil {
					fail(w, 409, "not_active", "run is not active")
					return
				}
				write(w, 202, map[string]string{"run_id": id, "state": "cancelling"})
				return
			}
		case "export":
			if r.Method == "GET" {
				record, events, e := s.Service.Store.Snapshot(id)
				if e != nil {
					fail(w, 409, "export_unavailable", "record or complete ordered event history unavailable")
					return
				}
				w.Header().Set("Content-Disposition", "attachment; filename=korix-history.json")
				exported := exportHistory(record, events)
				if exported.Coverage.Terminal {
					dir, de := s.Service.Store.Directory(id)
					if de != nil {
						fail(w, 409, "export_unavailable", "action evidence unavailable")
						return
					}
					info, de := os.Lstat(dir)
					if de != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
						fail(w, 409, "export_unavailable", "action evidence unavailable")
						return
					}
					timeline, de := readActionTimeline(dir)
					if de != nil {
						fail(w, 409, "export_unavailable", "action evidence invalid or unavailable")
						return
					}
					exported.Actions = &timeline
				}
				write(w, 200, exported)
				return
			}
		case "result":
			if r.Method == "GET" {
				if len(row.Result) == 0 {
					fail(w, 409, "result_unavailable", "result not yet available or missing")
					return
				}
				write(w, 200, row.Result)
				return
			}
		case "events":
			if r.Method == "GET" {
				s.events(w, r, id)
				return
			}
		}
	}
	fail(w, 405, "method_not_allowed", "method not allowed")
}
func (s *Server) events(w http.ResponseWriter, r *http.Request, id string) {
	after := uint64(0)
	cursor := r.URL.Query().Get("after_seq")
	if cursor == "" {
		cursor = r.Header.Get("Last-Event-ID")
	}
	if cursor != "" {
		n, e := strconv.ParseUint(cursor, 10, 64)
		if e != nil {
			fail(w, 400, "invalid_cursor", "invalid sequence cursor")
			return
		}
		after = n
	}
	events, e := s.Service.Store.Events(id, after)
	if e != nil {
		fail(w, 409, "event_history_invalid", "event history or cursor unavailable")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "stream_unavailable", "streaming unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		for _, ev := range events {
			ev = safeEvent(ev)
			b, _ := json.Marshal(ev)
			if _, e = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, b); e != nil {
				return
			}
			after = ev.Seq
		}
		flusher.Flush()
		row, e := s.Service.Store.Get(id)
		if e != nil {
			return
		}
		if row.State != "accepted" && row.State != "running" && row.State != "cancelling" {
			final, err := s.Service.Store.Events(id, after)
			if err != nil {
				return
			}
			for _, ev := range final {
				ev = safeEvent(ev)
				b, _ := json.Marshal(ev)
				if _, err = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, b); err != nil {
					return
				}
			}
			flusher.Flush()
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		events, e = s.Service.Store.Events(id, after)
		if e != nil {
			return
		}
	}
}
func (s *Server) Shutdown(ctx context.Context) error { return s.Service.Shutdown(ctx) }
