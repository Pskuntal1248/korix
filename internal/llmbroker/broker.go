// Package llmbroker is the host-side model client behind the gateway's llm
// tool. It speaks the widely implemented "chat completions" JSON shape, so it
// is provider-neutral: the operator names the endpoint, model and the
// environment variable holding the key. The agent controls none of those.
//
// Status: unit-tested against a local fake server only. It has never called a
// real provider.
package llmbroker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Config is fixed by the operator before the run.
type Config struct {
	Endpoint  string // full https URL of the chat-completions route
	Model     string
	KeyEnv    string // NAME of the env var in the Korix process holding the key
	MaxTokens int    // cap on the reply, sent to the provider
	MaxReply  int    // bytes read back and returned (default 16 KiB)
	Timeout   time.Duration
	// AllowLoopbackHTTP lets tests use a local http server. Never set by the CLI.
	AllowLoopbackHTTP bool
}

type Broker struct {
	cfg    Config
	key    string
	client *http.Client
}

// New validates the config and reads the key once. The key is never logged or
// included in an error.
func New(c Config) (*Broker, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, errors.New("llmbroker: endpoint must be a plain URL without credentials")
	}
	if u.Scheme != "https" {
		if !(c.AllowLoopbackHTTP && u.Scheme == "http" && isLoopback(u.Hostname())) {
			return nil, errors.New("llmbroker: endpoint must be https")
		}
	}
	if strings.TrimSpace(c.Model) == "" || c.KeyEnv == "" {
		return nil, errors.New("llmbroker: model and key env name are required")
	}
	key := os.Getenv(c.KeyEnv)
	if key == "" {
		return nil, fmt.Errorf("llmbroker: environment variable %s is empty", c.KeyEnv)
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = 512
	}
	if c.MaxReply <= 0 {
		c.MaxReply = 16 << 10
	}
	if c.Timeout <= 0 {
		c.Timeout = 30 * time.Second
	}
	cl := &http.Client{
		Timeout: c.Timeout,
		// A redirect could carry the key to another host: refuse all of them.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Broker{cfg: c, key: key, client: cl}, nil
}

func isLoopback(h string) bool {
	ip := net.ParseIP(h)
	return h == "localhost" || (ip != nil && ip.IsLoopback())
}

type chatReq struct {
	Model     string    `json:"model"`
	Messages  []message `json:"messages"`
	MaxTokens int       `json:"max_tokens"`
	Stream    bool      `json:"stream"`
}
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatResp struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
}

// Complete sends one user message and returns the first reply, bounded.
func (b *Broker) Complete(ctx context.Context, prompt string) (string, error) {
	body, _ := json.Marshal(chatReq{Model: b.cfg.Model, Messages: []message{{"user", prompt}}, MaxTokens: b.cfg.MaxTokens})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return "", errors.New("llmbroker: bad request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+b.key)
	resp, err := b.client.Do(req)
	if err != nil {
		return "", errors.New("llmbroker: request failed (details withheld)")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(b.cfg.MaxReply)*4+4096))
	if err != nil {
		return "", errors.New("llmbroker: reading reply failed")
	}
	if resp.StatusCode != http.StatusOK {
		// No retry: a 429 or error stops this call. The body is not echoed.
		return "", fmt.Errorf("llmbroker: provider returned status %d", resp.StatusCode)
	}
	var cr chatResp
	if json.Unmarshal(raw, &cr) != nil || len(cr.Choices) == 0 {
		return "", errors.New("llmbroker: unexpected reply shape")
	}
	out := cr.Choices[0].Message.Content
	if len(out) > b.cfg.MaxReply {
		out = out[:b.cfg.MaxReply]
	}
	return out, nil
}
