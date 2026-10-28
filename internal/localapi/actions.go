package localapi

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"io"
	"net/http"
	"os"
	"time"
)

type ActionCall struct {
	Sequence    uint64 `json:"sequence"`
	Tool        string `json:"tool"`
	StartedAt   string `json:"started_at"`
	EndedAt     string `json:"ended_at,omitempty"`
	Outcome     string `json:"outcome"`
	Status      int    `json:"status,omitempty"`
	OutputBytes int    `json:"output_bytes,omitempty"`
}
type ActionTimeline struct {
	APIVersion   string       `json:"api_version"`
	Available    bool         `json:"available"`
	Correlated   bool         `json:"correlated"`
	RecordedRows int          `json:"recorded_rows"`
	Completed    int          `json:"completed"`
	Uncertain    int          `json:"uncertain"`
	Calls        []ActionCall `json:"calls"`
	Limitations  []string     `json:"limitations"`
}

// Read only a terminal run's value-free journal, never the private trajectory.
// A closed boundary means a controller response was recorded, not that an effect
// succeeded, was delivered, or passed independent grading.
func readActionTimeline(dir string) (ActionTimeline, error) {
	out := ActionTimeline{APIVersion: "korix/action-timeline-v1alpha1", Calls: []ActionCall{}, Limitations: []string{"completed means a recorded controller response, not effect success, response delivery or independent repair proof", "arguments, outputs, prompts, targets, hidden checks and raw errors omitted", "unmatched starts remain uncertain; no action is resumed or retried"}}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return out, e
	}
	defer root.Close()
	st, e := root.Lstat("tool-actions.jsonl")
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 || st.Size() > 4<<20 {
		return out, errors.New("bounded regular action journal required")
	}
	f, e := root.Open("tool-actions.jsonl")
	if e != nil {
		return out, e
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil || !actual.Mode().IsRegular() || !os.SameFile(st, actual) {
		return out, errors.New("action journal identity changed")
	}
	raw, e := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if e != nil || len(raw) > 4<<20 {
		return out, errors.New("action journal unavailable")
	}
	rows := []gateway.Action{}
	scan := bufio.NewScanner(bytes.NewReader(raw))
	scan.Buffer(make([]byte, 4096), 65536)
	for scan.Scan() {
		var row gateway.Action
		if json.Unmarshal(scan.Bytes(), &row) != nil {
			return out, errors.New("invalid action row")
		}
		rows = append(rows, row)
		if len(rows) > 10000 {
			return out, errors.New("action row bound")
		}
	}
	if scan.Err() != nil {
		return out, scan.Err()
	}
	out.Available = true
	out.RecordedRows = len(rows)
	out.Correlated = true
	for _, row := range rows {
		if row.Sequence == 0 {
			out.Correlated = false
		}
	}
	if !out.Correlated {
		out.Limitations = append(out.Limitations, "legacy rows have no call sequence; pairing and completeness are unavailable")
		return out, nil
	}
	indices := map[uint64]int{}
	tools := map[uint64]string{}
	last := uint64(0)
	for _, row := range rows {
		if _, e := time.Parse(time.RFC3339Nano, row.At); e != nil {
			return out, errors.New("invalid action time")
		}
		if row.OutputBytes < 0 || row.OutputBytes > 16<<20 {
			return out, errors.New("invalid action byte count")
		}
		tool := safeActionTool(row.Tool)
		if row.Stage == "started" {
			if row.Sequence <= last || row.Status != 0 || row.OutputBytes != 0 {
				return out, errors.New("invalid action start sequence")
			}
			last = row.Sequence
			indices[row.Sequence] = len(out.Calls)
			tools[row.Sequence] = row.Tool
			out.Calls = append(out.Calls, ActionCall{Sequence: row.Sequence, Tool: tool, StartedAt: row.At, Outcome: "uncertain"})
			continue
		}
		idx, ok := indices[row.Sequence]
		if row.Stage != "ended" || !ok || out.Calls[idx].EndedAt != "" || tools[row.Sequence] != row.Tool || row.Status < 100 || row.Status > 599 {
			return out, errors.New("invalid action completion")
		}
		start, _ := time.Parse(time.RFC3339Nano, out.Calls[idx].StartedAt)
		end, _ := time.Parse(time.RFC3339Nano, row.At)
		if end.Before(start) {
			return out, errors.New("reversed action time")
		}
		call := &out.Calls[idx]
		call.EndedAt = row.At
		call.Outcome = "completed"
		call.Status = row.Status
		call.OutputBytes = row.OutputBytes
		out.Completed++
	}
	out.Uncertain = len(out.Calls) - out.Completed
	return out, nil
}
func safeActionTool(tool string) string {
	switch tool {
	case "postgres_lock_status", "release_postgres_lock", "replay_acknowledged_work", "restore_sqlite_backup", "submit_diagnosis", "set_service_config", "set_service_env", "service_http_get", "read_source", "write_source", "rebuild_app", "service_metrics", "service_logs", "reconnect_service", "restore_service_cpu", "service_status", "restart_service", "restart_app", "http_get", "get_env", "set_env", "submit", "llm", "llm_native", "logs", "shell", "read_file", "write_file", "unknown":
		return tool
	}
	return "unknown"
}
func (s *Server) actions(w http.ResponseWriter, r *http.Request, id string) {
	row, e := s.Service.Store.Get(id)
	if e != nil {
		fail(w, 404, "run_not_found", "run not found")
		return
	}
	if row.State == "accepted" || row.State == "running" || row.State == "cancelling" {
		fail(w, 409, "actions_active", "action timeline available after run stops")
		return
	}
	dir, e := s.Service.Store.Directory(id)
	if e != nil {
		fail(w, 409, "actions_unavailable", "action evidence unavailable")
		return
	}
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		fail(w, 409, "actions_unavailable", "action evidence unavailable")
		return
	}
	timeline, e := readActionTimeline(dir)
	if e != nil {
		fail(w, 409, "actions_unavailable", "action evidence invalid or unavailable")
		return
	}
	write(w, 200, timeline)
}
