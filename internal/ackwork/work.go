// Package ackwork defines bounded synthetic application writes and receipts.
// It never chooses an external destination, retries a POST or executes SQL.
package ackwork

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

var ErrFreshWriteRejected = errors.New("fresh application write rejected")

type Config struct {
	ReadPath   string `yaml:"read_path,omitempty" json:"read_path,omitempty"`
	IntervalMS int    `yaml:"interval_ms,omitempty" json:"interval_ms,omitempty"`
	Timing     string `yaml:"timing,omitempty" json:"timing,omitempty"`
	Path       string `yaml:"path" json:"path"`
	Fixture    string `yaml:"fixture" json:"fixture"`
}
type Plan struct {
	Config   Config            `json:"config"`
	SHA256   string            `json:"sha256"`
	Rows     int               `json:"rows"`
	Prepared dataseed.Prepared `json:"-"`
	Combined dataseed.Prepared `json:"-"`
}
type Event struct {
	Sequence      int    `json:"sequence"`
	State         string `json:"state"`
	RequestSHA256 string `json:"request_sha256"`
	Wall          string `json:"wall"`
}
type Report struct {
	Planned       int     `json:"planned"`
	Acknowledged  int     `json:"acknowledged"`
	Verified      bool    `json:"verified"`
	Passed        bool    `json:"passed"`
	FixtureSHA256 string  `json:"fixture_sha256"`
	Events        []Event `json:"events"`
}

func Prepare(root string, c Config, seed dataseed.Plan) (Plan, error) {
	return prepareVersion(root, c, seed, dataseed.Version)
}

// PreparePostgres reuses bounded transport/receipts with an explicitly versioned PG fixture.
func PreparePostgres(root string, c Config, seed dataseed.Prepared, policy string) (Plan, error) {
	p, e := prepareVersion(root, c, dataseed.Plan{Prepared: seed, Config: dataseed.Config{VerificationPolicy: policy}}, "korix/postgres-fixture-v1alpha1")
	if e == nil {
		e = postgresdata.ValidatePrepared(p.Combined)
	}
	return p, e
}
func prepareVersion(root string, c Config, seed dataseed.Plan, version string) (Plan, error) {
	p := Plan{Config: c}
	if c.Timing != "" && c.Timing != "after-fault" && c.Timing != "during-repair" && c.Timing != "after-repair" {
		return p, errors.New("ack timing must be omitted, after-fault, during-repair or after-repair")
	}
	if e := ValidateCadence(c); e != nil {
		return p, e
	}
	u, e := url.Parse(c.Path)
	if e != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(c.Path, "/") || strings.HasPrefix(c.Path, "//") || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(c.Path, "\x00\r\n\\") || len(c.Path) > 256 || path.Clean(c.Path) != c.Path {
		return p, errors.New("ack work needs explicit app-only literal path")
	}
	if c.Timing == "after-repair" {
		if e := ValidateFreshRead(c); e != nil {
			return p, e
		}
	} else if c.ReadPath != "" {
		return p, errors.New("read_path is only for after-repair work")
	}
	if c.Fixture == "" || strings.HasPrefix(c.Fixture, "/") || strings.Contains(c.Fixture, `\`) || path.Clean(c.Fixture) != c.Fixture || strings.HasPrefix(c.Fixture, "../") {
		return p, errors.New("ack fixture required")
	}
	if seed.Config.VerificationPolicy != "preserve-original" {
		return p, errors.New("ack work requires preserve-original seeded adapter")
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return p, e
	}
	defer r.Close()
	parts := strings.Split(c.Fixture, "/")
	for i := range parts {
		st, e := r.Lstat(strings.Join(parts[:i+1], "/"))
		if e != nil || st.Mode()&os.ModeSymlink != 0 {
			return p, errors.New("regular ack fixture path required")
		}
	}
	f, e := r.Open(c.Fixture)
	if e != nil {
		return p, e
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return p, errors.New("bounded ack fixture required")
	}
	var fixture dataseed.Fixture
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&fixture) != nil || fixture.APIVersion != version {
		return p, errors.New("explicit ack fixture version required")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return p, errors.New("one ack fixture required")
	}
	fixture.APIVersion = dataseed.Version
	raw, _ = json.Marshal(fixture)
	p.Prepared, e = dataseed.Parse(bytes.NewReader(raw))
	if e != nil || p.Prepared.Rows < 1 || p.Prepared.Rows > 10 {
		return p, errors.New("ack work requires1..10 valid declared synthetic rows")
	}
	combined := seed.Prepared.Fixture
	combined.Tables = append([]dataseed.Table(nil), combined.Tables...)
	for _, table := range p.Prepared.Fixture.Tables {
		found := false
		for i, t := range combined.Tables {
			if t.Name != table.Name {
				continue
			}
			a, _ := json.Marshal(t.Columns)
			b, _ := json.Marshal(table.Columns)
			if !bytes.Equal(a, b) {
				return p, errors.New("ack schema must match seed")
			}
			combined.Tables[i].Rows = append(append([][]json.RawMessage(nil), t.Rows...), table.Rows...)
			found = true
		}
		if !found {
			return p, errors.New("ack table must exist in seed")
		}
	}
	raw, _ = json.Marshal(combined)
	p.Combined, e = dataseed.Parse(bytes.NewReader(raw))
	if e != nil {
		return p, e
	}
	if e = dataseed.ValidateVerificationPolicy("preserve-original", p.Combined); e != nil {
		return p, e
	}
	if c.Timing == "after-repair" && len(p.Combined.Fixture.Tables) != 1 {
		return p, errors.New("fresh read initially requires one declared table")
	}
	p.Rows = p.Prepared.Rows
	p.SHA256 = p.Prepared.SHA256
	return p, nil
}

// Execute refreshes only the controller-selected app base; no POST retries.
// Persist intent before effect, receipt before proceeding. Interrupted/uncertain
// writes are unscored and must not be silently replayed.
func Execute(c context.Context, p Plan, base func() string, persist func(Event) error) (Report, error) {
	if e := ValidateCadence(p.Config); e != nil {
		return Report{}, e
	}
	r := Report{Planned: p.Rows, FixtureSHA256: p.SHA256}
	encoded, _ := json.Marshal(p.Prepared.Fixture)
	checked, e := dataseed.Parse(bytes.NewReader(encoded))
	if e != nil || checked.SHA256 != p.SHA256 || checked.Rows != p.Rows || p.Rows < 1 || p.Rows > 10 || base == nil {
		return r, errors.New("ack work plan invalid")
	}
	u, e := url.Parse(p.Config.Path)
	if e != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(p.Config.Path, "/") || strings.HasPrefix(p.Config.Path, "//") || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || path.Clean(p.Config.Path) != p.Config.Path {
		return r, errors.New("ack path invalid")
	}
	if persist == nil {
		return r, errors.New("durable receipt sink required")
	}
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, table := range p.Prepared.Fixture.Tables {
		for _, row := range table.Rows {
			if p.Config.Timing == "during-repair" && r.Acknowledged > 0 {
				ms := p.Config.IntervalMS
				if ms == 0 {
					ms = 1000
				}
				timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
				select {
				case <-c.Done():
					timer.Stop()
					return r, c.Err()
				case <-timer.C:
				}
			}
			if e := c.Err(); e != nil {
				return r, e
			}
			body, _ := json.Marshal(struct {
				Table string            `json:"table"`
				Row   []json.RawMessage `json:"row"`
			}{table.Name, row})
			event := Event{Sequence: r.Acknowledged + 1, State: "intent", RequestSHA256: fmt.Sprintf("%x", sha256.Sum256(body)), Wall: time.Now().UTC().Format(time.RFC3339Nano)}
			if e := persist(event); e != nil {
				return r, e
			}
			r.Events = append(r.Events, event)
			origin, e := url.Parse(base())
			if e != nil || origin.Scheme != "http" || origin.Host == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" && origin.Path != "/" {
				return r, errors.New("current app address unavailable")
			}
			ip := net.ParseIP(origin.Hostname())
			if ip == nil || !ip.IsLoopback() {
				return r, errors.New("ack work requires controller-selected loopback app address")
			}
			origin.Path = p.Config.Path
			req, e := http.NewRequestWithContext(c, "POST", origin.String(), bytes.NewReader(body))
			if e != nil {
				return r, e
			}
			req.Header.Set("Content-Type", "application/json")
			resp, e := client.Do(req)
			if e != nil {
				return r, errors.New("ack work outcome uncertain; no retry")
			}
			raw, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
			resp.Body.Close()
			if p.Config.Timing == "after-repair" && e == nil && len(raw) <= 65536 && resp.StatusCode >= 400 && resp.StatusCode < 500 {
				return r, ErrFreshWriteRejected
			}
			if e != nil || len(raw) > 65536 || resp.StatusCode != 201 {
				return r, errors.New("ack work not confirmed")
			}
			actual, e := jsonoracle.Decode(string(raw))
			expected, _ := jsonoracle.Decode(`{"accepted":true,"record":` + string(body) + `}`)
			a, _ := json.Marshal(actual)
			b, _ := json.Marshal(expected)
			if e != nil || !bytes.Equal(a, b) {
				return r, errors.New("ack reply mismatch")
			}
			event.State = "acknowledged"
			event.Wall = time.Now().UTC().Format(time.RFC3339Nano)
			if e = persist(event); e != nil {
				return r, e
			}
			r.Events = append(r.Events, event)
			r.Acknowledged++
		}
	}
	return r, nil
}

// ValidateReceipts binds the immutable originally accepted work to each exact
// declared request in order. A planned row is not an acknowledgment on its own.
func ValidateReceipts(p Plan, r Report) error {
	if !r.Verified || !r.Passed || r.Planned != p.Rows || r.Acknowledged != p.Rows || r.FixtureSHA256 != p.SHA256 || len(r.Events) != p.Rows*2 {
		return errors.New("complete verified original acknowledgments required")
	}
	i := 0
	for _, table := range p.Prepared.Fixture.Tables {
		for _, row := range table.Rows {
			body, _ := json.Marshal(struct {
				Table string            `json:"table"`
				Row   []json.RawMessage `json:"row"`
			}{table.Name, row})
			hash := fmt.Sprintf("%x", sha256.Sum256(body))
			for offset, state := range []string{"intent", "acknowledged"} {
				event := r.Events[i*2+offset]
				if event.Sequence != i+1 || event.State != state || event.RequestSHA256 != hash {
					return errors.New("original receipt binding mismatch")
				}
				if _, e := time.Parse(time.RFC3339Nano, event.Wall); e != nil {
					return errors.New("receipt time invalid")
				}
			}
			i++
		}
	}
	if i != p.Rows {
		return errors.New("receipt plan rows changed")
	}
	return nil
}

// ValidateCadence keeps synthetic write traffic bounded and opt-in.
func ValidateCadence(c Config) error {
	if c.Timing == "during-repair" {
		if c.IntervalMS != 0 && (c.IntervalMS < 100 || c.IntervalMS > 5000) {
			return errors.New("during-repair interval_ms must be100..5000 or omitted for1000")
		}
	} else if c.IntervalMS != 0 {
		return errors.New("interval_ms requires during-repair timing")
	}
	return nil
}
