package dockerbackend

import (
	"context"
	"encoding/json"
	"errors"
)

// ServiceStatus reveals state, not image config, host paths or Docker IDs.
func (b *Backend) ServiceStatus(ctx context.Context) (string, error) {
	if b.name == "" {
		return "", errors.New("status before setup")
	}
	st, e := b.state(ctx)
	if e != nil {
		return "", e
	}
	out, e := json.Marshal(struct {
		Running  bool   `json:"running"`
		Status   string `json:"status"`
		ExitCode int    `json:"exit_code"`
	}{st.Running, st.Status, st.ExitCode})
	return string(out), e
}
