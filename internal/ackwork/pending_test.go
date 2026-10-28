package ackwork

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPendingCadenceCancelNoRetryAndJoinedReport(t *testing.T) {
	p := prepared(t)
	p.Config.Timing = "during-repair"
	p.Config.IntervalMS = 1000
	f, e := dataseed.Parse(strings.NewReader(strings.Replace(fixture, `[3,"new"]`, `[3,"new"],[4,"next"]`, 1)))
	if e != nil {
		t.Fatal(e)
	}
	p.Prepared = f
	p.SHA256 = f.SHA256
	p.Rows = 2
	var hits atomic.Int32
	receipt := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var row any
		json.NewDecoder(r.Body).Decode(&row)
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"accepted": true, "record": row})
	}))
	defer srv.Close()
	pending := Start(context.Background(), p, srv.URL, func(ev Event) error {
		if ev.State == "acknowledged" {
			receipt <- struct{}{}
		}
		return nil
	})
	select {
	case <-receipt:
	case <-time.After(time.Second):
		t.Fatal("no first receipt")
	}
	pending.Cancel()
	r, e := pending.Wait(context.Background())
	if e == nil || r.Acknowledged != 1 || hits.Load() != 1 {
		t.Fatal(r, e, hits.Load())
	}
	again, e2 := pending.Wait(context.Background())
	if again != r || e2 != e {
		t.Fatal("wait not stable")
	}
}
func TestInvalidCadenceCannotWrite(t *testing.T) {
	for _, c := range []Config{{IntervalMS: 100}, {Timing: "during-repair", IntervalMS: 99}, {Timing: "during-repair", IntervalMS: 5001}} {
		p := prepared(t)
		p.Config = c
		if _, e := Execute(context.Background(), p, func() string { t.Fatal("invalid plan accessed endpoint"); return "" }, func(Event) error { return nil }); e == nil {
			t.Fatal(c)
		}
	}
}
