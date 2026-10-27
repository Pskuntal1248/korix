package dockerbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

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
		return "", err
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
