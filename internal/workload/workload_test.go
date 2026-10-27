package workload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

func testInput() *scenario.Scenario {
	return &scenario.Scenario{Workload: &scenario.Workload{Checks: []string{"x"}, Samples: 2, Interval: scenario.Duration{Duration: time.Second}}, Checks: []scenario.Check{{ID: "x", Type: scenario.CheckHTTP, Path: "/"}}}
}
func TestMeasuresFailuresAndStopsRedirect(t *testing.T) {
	var external atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { external.Add(1) }))
	defer other.Close()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 2 {
			http.Redirect(w, r, other.URL, 302)
		}
	}))
	defer srv.Close()
	report, err := Measure(context.Background(), testInput(), func() *checks.Env { return &checks.Env{BaseURL: srv.URL} })
	if err != nil || report.Passed || report.Requests != 2 || report.Failed != 1 || external.Load() != 0 {
		t.Fatalf("report%+v err%v ext%d", report, err, external.Load())
	}
}
func TestStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Measure(ctx, testInput(), func() *checks.Env { t.Fatal("probed canceled workload"); return nil })
	if err != context.Canceled {
		t.Fatal(err)
	}
}
func TestInfrastructureNotAppFailure(t *testing.T) {
	_, err := Measure(context.Background(), testInput(), func() *checks.Env {
		return &checks.Env{BaseURL: "http://127.0.0.1:1", Stopped: func(context.Context) (string, bool, error) { return "", false, context.Canceled }}
	})
	if err == nil {
		t.Fatal("infra accepted")
	}
}
