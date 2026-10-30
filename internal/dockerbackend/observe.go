package dockerbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// stoppedAppObservation runs only after the HTTP request itself failed. It
// returns a non-HTTP observation solely when Docker verifies that this run's
// app container, running the pinned image, has exited or died. Anything else
// (cancellation, an inspect failure, a running app that dropped the
// connection, a transitional or unrecognised state) returns the original
// request error so the run stops. It performs no retry and no mutation.
func (b *Backend) stoppedAppObservation(ctx context.Context, requestErr error) (string, error) {
	if ctx.Err() != nil {
		return "", requestErr
	}
	read := b.ResourceReader
	if read == nil {
		read = b.Exec
	}
	st, err := dockercli.InspectRunApp(ctx, read, b.name, b.RunID, b.cur.Image)
	if ctx.Err() != nil || err != nil || !st.KnownStopped() {
		return "", requestErr
	}
	out, err := json.Marshal(struct {
		Kind     string `json:"kind"`
		Reason   string `json:"reason"`
		Running  bool   `json:"running"`
		State    string `json:"state"`
		ExitCode int    `json:"exit_code"`
	}{"app_state", "app_not_running", false, st.Status, st.ExitCode})
	if err != nil {
		return "", requestErr
	}
	return string(out), nil
}

// HTTPGet observes only this run's app. No arbitrary network target, redirect,
// credentials, caller headers or access to controller checks/artifacts.
func (b *Backend) HTTPGet(ctx context.Context, p string) (string, error) {
	u, err := url.Parse(p)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || u.Fragment != "" {
		return "", fmt.Errorf("app observation requires a relative absolute-path")
	}
	env := b.CheckEnv()
	if env == nil || env.BaseURL == "" {
		return "", fmt.Errorf("app observation unavailable before setup")
	}
	base := env.BaseURL
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+p, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return b.stoppedAppObservation(ctx, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8193))
	if err != nil {
		return "", err
	}
	truncated := len(data) > 8192
	if truncated {
		data = data[:8192]
	}
	out, err := json.Marshal(struct {
		Status    int    `json:"status"`
		Body      string `json:"body"`
		Truncated bool   `json:"truncated"`
	}{resp.StatusCode, string(data), truncated})
	return string(out), err
}
