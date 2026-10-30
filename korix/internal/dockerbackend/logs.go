package dockerbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ServiceLogs is an explicit model-visible disclosure of this service's bounded
// logs. Best-effort credential filtering does not make arbitrary app logs safe.
func (b *Backend) ServiceLogs(ctx context.Context) (string, error) {
	if b.name == "" {
		return "", errors.New("logs before setup")
	}
	f := b.ServiceLogReader
	if f == nil {
		f = dockercli.OSServiceLogs
	}
	out, tr, e := f(ctx, b.name)
	if e != nil {
		return "", errors.New("service logs unavailable")
	}
	if len(out) > 8192 {
		out = out[len(out)-8192:]
		tr = true
	}
	out = redactLog(out)
	data, e := json.Marshal(struct {
		Text             string `json:"text"`
		Truncated        bool   `json:"truncated"`
		MaxLines         int    `json:"max_lines"`
		CredentialFilter string `json:"credential_filter"`
	}{out, tr, 100, "best-effort; untrusted private app data"})
	return string(data), e
}
