package runner

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type duringWriteFake struct {
	*fakeBackend
	pending    *ackwork.Pending
	server     *httptest.Server
	active     atomic.Int32
	reconciled bool
	tornActive bool
	mode       string
	release    chan struct{}
}

func (f *duringWriteFake) StartAcknowledgedWork(c context.Context) (*ackwork.Pending, error) {
	fixture := `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[3],[4]]}]}`
	p, e := dataseed.Parse(strings.NewReader(fixture))
	if e != nil {
		return nil, e
	}
	f.release = make(chan struct{})
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.active.Add(1)
		defer f.active.Add(-1)
		select {
		case <-r.Context().Done():
		case <-f.release:
		}
	}))
	f.pending = ackwork.Start(c, ackwork.Plan{Config: ackwork.Config{Timing: "during-repair", Path: "/write", IntervalMS: 100}, Prepared: p, SHA256: p.SHA256, Rows: 2}, f.server.URL, func(ackwork.Event) error { return nil })
	return f.pending, nil
}
func (f *duringWriteFake) ReconcileAcknowledgedWork(context.Context, *ackwork.Report) error {
	f.reconciled = true
	return nil
}
func (f *duringWriteFake) Teardown(c context.Context) error {
	if f.pending != nil {
		ctx, cancel := context.WithTimeout(c, time.Second)
		defer cancel()
		_, e := f.pending.Wait(ctx)
		if e == nil {
			f.tornActive = true
		}
	}
	return f.fakeBackend.Teardown(c)
}
func TestDuringWriteCancelledAndJoinedBeforeTeardown(t *testing.T) {
	s, e := scenario.Load("../../test/multiservice/ack-work-scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	s.App.Data.Acknowledged.Timing = "during-repair"
	s.RestartProbe = nil
	s.Preserve = nil
	s.Checks = []scenario.Check{{ID: "up", Type: "http", Path: "/"}}
	s.Faults[0].Expect = []string{"up"}
	s.Limits = scen(t, y).Limits
	f := &duringWriteFake{fakeBackend: newFake()}
	defer f.srv.Close()
	l, e := ledger.Open(filepath.Join(t.TempDir(), "events"), "run")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	a := fnAgent(func(context.Context) error { return errors.New("agent stopped") })
	res, e := Run(context.Background(), s, f, a, l)
	if f.server != nil {
		close(f.release)
		f.server.Close()
	}
	if e == nil || res.Passed || res.Scored || res.Reason != "during_write_unverifiable" || f.reconciled || f.tornActive || f.torndown.Load() != 1 {
		t.Fatal(res, e, f.tornActive)
	}
}
