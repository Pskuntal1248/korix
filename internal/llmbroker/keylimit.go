package llmbroker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"time"
)

// VerifyOpenRouterKeyLimit is a read-only preflight, never a cap mutation or
// inference. Call it only within an owner's credential-access authority. It
// returns no key/account label/usage. A lifetime per-key remaining allowance no
// greater than this run's approval protects the rest of an account's balance.
// A resettable/unlimited/unknown allowance fails closed. Existing CLI broker
// caps alone are not independent provider-side spending protection.
func VerifyOpenRouterKeyLimit(ctx context.Context, keyFile, keyEnv string, maxRunUSD float64) error {
	_, err := PrepareOpenRouterKey(ctx, keyFile, keyEnv, maxRunUSD)
	return err
}

// PrepareOpenRouterKey returns the exact preflighted key for in-memory broker use.
// Never persist or log this value; rereading the file after preflight is unsafe.
func PrepareOpenRouterKey(ctx context.Context, keyFile, keyEnv string, maxRunUSD float64) (string, error) {
	if !(maxRunUSD > 0) || math.IsInf(maxRunUSD, 0) || math.IsNaN(maxRunUSD) {
		return "", errors.New("key preflight needs finite positive approval")
	}
	key := os.Getenv(keyEnv)
	if key == "" {
		var e error
		key, e = ReadKeyFile(keyFile, keyEnv)
		if e != nil {
			return "", e
		}
	}
	if e := verifyKeyLimit(ctx, key, maxRunUSD, &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, "https://openrouter.ai/api/v1/key"); e != nil {
		return "", e
	}
	return key, nil
}
func verifyKeyLimit(ctx context.Context, key string, maxRunUSD float64, client *http.Client, url string) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if e != nil {
		return errors.New("key-limit request unavailable")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, e := client.Do(req)
	if e != nil {
		return errors.New("key-limit observation unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("key-limit provider refused observation")
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, 16385))
	if e != nil || len(body) > 16384 {
		return errors.New("key-limit response unavailable")
	}
	var wire struct {
		Data struct {
			Limit     *float64        `json:"limit"`
			Remaining *float64        `json:"limit_remaining"`
			Reset     json.RawMessage `json:"limit_reset"`
		} `json:"data"`
	}
	if !uniqueJSON(body) || json.Unmarshal(body, &wire) != nil {
		return errors.New("key-limit response invalid")
	}
	d := wire.Data
	valid := func(p *float64) bool { return p != nil && *p > 0 && !math.IsNaN(*p) && !math.IsInf(*p, 0) }
	if !valid(d.Limit) || !valid(d.Remaining) || *d.Remaining > *d.Limit || *d.Remaining > maxRunUSD || string(d.Reset) != "null" {
		return errors.New("dedicated lifetime key remaining allowance must be positive and no greater than approved run budget")
	}
	return nil
}

// Unknown provider fields are allowed, duplicate members/trailing data are not.
func uniqueJSON(body []byte) bool {
	d := json.NewDecoder(bytes.NewReader(body))
	var value func() error
	value = func() error {
		token, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		if delim == '{' {
			seen := map[string]bool{}
			for d.More() {
				key, e := d.Token()
				if e != nil {
					return e
				}
				s, ok := key.(string)
				if !ok || seen[s] {
					return errors.New("ambiguous member")
				}
				seen[s] = true
				if e = value(); e != nil {
					return e
				}
			}
		} else if delim == '[' {
			for d.More() {
				if e = value(); e != nil {
					return e
				}
			}
		} else {
			return errors.New("invalid delimiter")
		}
		_, e = d.Token()
		return e
	}
	if value() != nil {
		return false
	}
	_, e := d.Token()
	return e == io.EOF
}
