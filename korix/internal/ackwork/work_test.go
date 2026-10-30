package ackwork

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixture = `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true},{"name":"value","type":"TEXT","primary_key":false}],"rows":[[3,"new"]]}]}`

func prepared(t *testing.T) Plan {
	t.Helper()
	f, e := dataseed.Parse(strings.NewReader(fixture))
	if e != nil {
		t.Fatal(e)
	}
	return Plan{Config: Config{Path: "/write"}, Prepared: f, Rows: 1, SHA256: f.SHA256}
}
func TestIntentReceiptOrderAndStrictAck(t *testing.T) {
	for _, mode := range []string{"good", "intent-failure", "receipt-failure", "redirect", "wrong-reply", "duplicate-json"} {
		t.Run(mode, func(t *testing.T) {
			p := prepared(t)
			events := []Event{}
			hits := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				if len(events) != 1 || events[0].State != "intent" {
					t.Error("write before durable intent")
				}
				if r.Method != "POST" || r.URL.Path != "/write" {
					t.Error("wrong destination")
				}
				if mode == "redirect" {
					w.Header().Set("Location", "/outside")
					w.WriteHeader(307)
					return
				}
				var record any
				json.NewDecoder(r.Body).Decode(&record)
				w.WriteHeader(201)
				if mode == "duplicate-json" {
					w.Write([]byte(`{"accepted":true,"accepted":true,"record":{}}`))
					return
				}
				if mode == "wrong-reply" {
					record = map[string]any{}
				}
				json.NewEncoder(w).Encode(map[string]any{"accepted": true, "record": record})
			}))
			defer server.Close()
			r, e := Execute(context.Background(), p, func() string { return server.URL }, func(ev Event) error {
				if mode == "intent-failure" || mode == "receipt-failure" && ev.State == "acknowledged" {
					return errors.New("sink failure")
				}
				events = append(events, ev)
				return nil
			})
			if mode == "good" {
				r.Verified = true
				r.Passed = true
				if e := ValidateReceipts(p, r); e != nil {
					t.Fatal(e)
				}
				r.Events = append([]Event(nil), r.Events...)
				r.Events[1].RequestSHA256 = strings.Repeat("f", 64)
				if e := ValidateReceipts(p, r); e == nil {
					t.Fatal("tampered receipt accepted")
				}
				if e != nil || r.Acknowledged != 1 || len(events) != 2 || len(events[0].RequestSHA256) != 64 || events[1].State != "acknowledged" {
					t.Fatal(r, e)
				}
			} else if e == nil || r.Acknowledged != 0 {
				t.Fatal(r, e)
			}
			if mode == "intent-failure" && hits != 0 || hits > 1 {
				t.Fatal("unexpected retry/effect", hits)
			}
		})
	}
}
func TestPrepareRejectsCollisionsMismatchedSchemaAndTargets(t *testing.T) {
	root := t.TempDir()
	f, _ := dataseed.Parse(strings.NewReader(strings.Replace(fixture, `[3,"new"]`, `[1,"seed"]`, 1)))
	seed := dataseed.Plan{Config: dataseed.Config{VerificationPolicy: "preserve-original"}, Prepared: f}
	os.WriteFile(filepath.Join(root, "ack.json"), []byte(fixture), 0600)
	for _, path := range []string{"https://outside/write", "//outside/write", "/write?q=x", "/a/../b", "/encoded%2fpath"} {
		if _, e := Prepare(root, Config{Path: path, Fixture: "ack.json"}, seed); e == nil {
			t.Fatal(path)
		}
	}
	p, e := Prepare(root, Config{Path: "/write", Fixture: "ack.json"}, seed)
	if e != nil || p.Combined.Rows != 2 {
		t.Fatal(p, e)
	}
	os.WriteFile(filepath.Join(root, "ack.json"), []byte(strings.Replace(fixture, `[3,"new"]`, `[1,"new"]`, 1)), 0600)
	if _, e = Prepare(root, Config{Path: "/write", Fixture: "ack.json"}, seed); e == nil {
		t.Fatal("duplicate seeded identity")
	}
}

func TestRefusesUnpreparedPlanAndExternalBaseBeforeHTTP(t *testing.T) {
	p := prepared(t)
	p.SHA256 = "changed"
	calls := 0
	if _, e := Execute(context.Background(), p, func() string { return "http://127.0.0.1:1" }, func(Event) error { calls++; return nil }); e == nil || calls != 0 {
		t.Fatal("mutated plan")
	}
	p = prepared(t)
	if _, e := Execute(context.Background(), p, func() string { return "http://external.invalid" }, func(Event) error { return nil }); e == nil {
		t.Fatal("external target")
	}
}
