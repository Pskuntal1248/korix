package ackwork

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"
)

func ValidateFreshRead(c Config) error {
	p := c.ReadPath
	u, e := url.Parse(p)
	if e != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(p, "\x00\r\n\\") || len(p) > 256 || path.Clean(p) != p {
		return errors.New("after-repair read_path requires fixed app-only literal path")
	}
	return nil
}

// VerifyFreshRead refreshes only the admitted primary endpoint, never redirects,
// and compares complete typed rows for the one declared write table. Other
// declared tables remain independently required by the full backing oracle.
func VerifyFreshRead(c context.Context, p Plan, base string) error {
	if p.Config.Timing != "after-repair" || len(p.Prepared.Fixture.Tables) != 1 {
		return errors.New("fresh one-table plan required")
	}
	if e := ValidateFreshRead(p.Config); e != nil {
		return e
	}
	u, e := url.Parse(base)
	if e != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Hostname() != "127.0.0.1" || u.Port() == "" {
		return errors.New("fresh read requires controller loopback endpoint")
	}
	u.Path = p.Config.ReadPath
	u.RawPath = ""
	req, e := http.NewRequestWithContext(c, "GET", u.String(), nil)
	if e != nil {
		return e
	}
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return errors.New("fresh application read unavailable")
	}
	defer resp.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if e != nil || len(raw) > 65536 || resp.StatusCode != 200 {
		return errors.New("fresh application read failed")
	}
	actual, e := jsonoracle.Decode(string(raw))
	if e != nil {
		return errors.New("fresh application JSON invalid")
	}
	var expectedRows any
	for _, table := range p.Combined.Fixture.Tables {
		if table.Name == p.Prepared.Fixture.Tables[0].Name {
			expectedRows = table.Rows
		}
	}
	if expectedRows == nil {
		return errors.New("fresh read table missing from combined oracle")
	}
	expectedRaw, _ := json.Marshal(expectedRows)
	expected, e := jsonoracle.Decode(string(expectedRaw))
	if e != nil {
		return e
	}
	a, ok := actual.([]any)
	b, bok := expected.([]any)
	if !ok || !bok || len(a) != len(b) {
		return errors.New("fresh application row count mismatch")
	}
	encode := func(rows []any) ([]string, error) {
		out := []string{}
		for _, row := range rows {
			if _, ok := row.([]any); !ok {
				return nil, errors.New("typed row arrays required")
			}
			raw, _ := json.Marshal(row)
			out = append(out, string(raw))
		}
		sort.Strings(out)
		return out, nil
	}
	aa, e := encode(a)
	if e != nil {
		return e
	}
	bb, e := encode(b)
	if e != nil {
		return e
	}
	ar, _ := json.Marshal(aa)
	br, _ := json.Marshal(bb)
	if !bytes.Equal(ar, br) {
		return errors.New("fresh application rows mismatch")
	}
	return nil
}
