package dockercli

import (
	"context"
	"fmt"
	"os/exec"
	"sync"
)

// tailCapture keeps the last limit bytes while draining both process streams.
// A single huge log line cannot grow controller memory without bound.
type tailCapture struct {
	mu        sync.Mutex
	data      []byte
	limit     int
	truncated bool
}

func (w *tailCapture) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	if len(p) >= w.limit {
		w.truncated = w.truncated || len(w.data) > 0 || len(p) > w.limit
		w.data = append(w.data[:0], p[len(p)-w.limit:]...)
	} else {
		over := len(w.data) + len(p) - w.limit
		if over > 0 {
			copy(w.data, w.data[over:])
			w.data = w.data[:len(w.data)-over]
			w.truncated = true
		}
		w.data = append(w.data, p...)
	}
	return n, nil
}

// OSServiceLogs has no caller-selected flags, paths or command. Useful Docker
// log stderr is included, but command errors never become agent observations.
func OSServiceLogs(ctx context.Context, name string) (string, bool, error) {
	return captureServiceLogs(exec.CommandContext(ctx, "docker", "logs", "--tail", "100", "--timestamps", name))
}
func captureServiceLogs(cmd *exec.Cmd) (string, bool, error) {
	w := &tailCapture{limit: 8192}
	cmd.Stdout = w
	cmd.Stderr = w
	if e := cmd.Run(); e != nil {
		return "", false, fmt.Errorf("service logs unavailable: %w", e)
	}
	return string(w.data), w.truncated, nil
}
