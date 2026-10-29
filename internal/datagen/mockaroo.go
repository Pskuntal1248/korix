package datagen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// MockarooDocsURL is the public API documentation this adapter is grounded
// in: POST /api/generate.json with the field specification as the JSON body
// and array=true returns the generated rows as a JSON array of objects.
// (generate.sql returns SQL insert text instead, which this loader never
// parses.)
const MockarooDocsURL = "https://mockaroo.com/api/docs"

// HTTPOpts configures the bounded Mockaroo generate.json execution adapter.
// The owner supplies Key out of band; it is sent only as the documented
// "key" query parameter to BaseURL and never appears in errors, logs or
// evidence. Execution permission is separate: this adapter only performs a
// request the caller was explicitly granted to make.
type HTTPOpts struct {
	BaseURL  string       // default https://mockaroo.com
	Key      string       // required; redacted from all errors
	Client   *http.Client // optional; default 30s total timeout
	MaxRows  int          // bound per request; default 10000
	MaxBytes int64        // bound response size; default 8 MiB
	// Attempts defaults to 1: no automatic retry. Mockaroo documents no
	// idempotency for generate.json and a 5xx alone does not prove the
	// generation was not accepted or billed, so any extra attempt is an
	// explicit operator opt-in and retries only explicit 5xx refusals;
	// transport failures, 3xx and 4xx are always terminal.
	Attempts int
}

// FetchAPI returns a FetchRows that executes plan requests against the
// Mockaroo generate.json endpoint with bounded size, timeout and retry.
// Response bodies are validated as JSON row arrays; nothing is persisted or
// logged beyond counts.
func FetchAPI(opts HTTPOpts) (FetchRows, error) {
	if opts.BaseURL == "" {
		opts.BaseURL = "https://mockaroo.com"
	}
	if opts.Key == "" {
		return nil, errors.New("an owner-supplied API key is required; pass it via the environment, never in chat or files")
	}
	if opts.MaxRows <= 0 {
		opts.MaxRows = 10000
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 8 << 20
	}
	if opts.Attempts <= 0 {
		opts.Attempts = 1
	}
	client := opts.Client
	if client == nil {
		// Redirects are never followed: a 3xx would forward the key-bearing
		// URL to an unvetted target, and a retried POST could double-charge.
		client = &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return func(ctx context.Context, body []byte) ([]map[string]any, error) {
		var req Request
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, fmt.Errorf("invalid plan request: %w", err)
		}
		if req.Count <= 0 || req.Count > opts.MaxRows {
			return nil, fmt.Errorf("table %s: row count %d outside bound 1..%d", req.Table, req.Count, opts.MaxRows)
		}
		fields := make([]map[string]any, 0, len(req.Fields))
		for _, f := range req.Fields {
			wire := map[string]any{"name": f.Name, "type": f.Type}
			for k, v := range f.Params {
				wire[k] = v
			}
			fields = append(fields, wire)
		}
		payload, err := json.Marshal(map[string]any{"fields": fields})
		if err != nil {
			return nil, err
		}
		endpoint, err := url.Parse(opts.BaseURL + "/api/generate.json")
		if err != nil {
			return nil, err
		}
		q := endpoint.Query()
		q.Set("key", opts.Key)
		q.Set("count", fmt.Sprint(req.Count))
		q.Set("array", "true")
		endpoint.RawQuery = q.Encode()
		var lastErr error
		for attempt := 0; attempt < opts.Attempts; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(200 * time.Millisecond):
				}
			}
			rows, retry, err := fetchOnce(ctx, client, endpoint.String(), payload, opts.MaxBytes)
			if err == nil {
				return rows, nil
			}
			lastErr = err
			if !retry {
				break
			}
		}
		return nil, lastErr
	}, nil
}

// fetchOnce performs one bounded POST. The URL (which carries the key) never
// appears in returned errors.
func fetchOnce(ctx context.Context, client *http.Client, endpoint string, payload []byte, maxBytes int64) (rows []map[string]any, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		// A transport failure is ambiguous: the server may have accepted the
		// request and charged credits, so it is never retried blindly.
		return nil, false, errors.New("generation request failed at transport level")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		// Only an explicit 5xx server refusal is retried; 3xx (unfollowed),
		// 4xx and any ambiguous outcome are terminal to protect credits.
		return nil, resp.StatusCode >= 500, fmt.Errorf("generation endpoint returned status %d", resp.StatusCode)
	}
	limited := io.LimitReader(resp.Body, maxBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, false, errors.New("reading generation response failed")
	}
	if int64(len(raw)) > maxBytes {
		return nil, false, fmt.Errorf("generation response exceeds %d-byte bound", maxBytes)
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, false, errors.New("generation response is not a JSON row array")
	}
	return rows, false, nil
}
