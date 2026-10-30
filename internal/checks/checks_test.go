package checks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

func dur(d time.Duration) scenario.Duration { return scenario.Duration{Duration: d} }

func server(status *atomic.Int32, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write([]byte(body))
	}))
}

func TestHTTPCheck(t *testing.T) {
	var st atomic.Int32
	st.Store(200)
	srv := server(&st, `{"orders":[]}`)
	defer srv.Close()
	env := &Env{BaseURL: srv.URL}
	ctx := context.Background()

	if r := Once(ctx, env, scenario.Check{ID: "a", Type: scenario.CheckHTTP, Path: "/"}); !r.Passed {
		t.Fatalf("want pass: %+v", r)
	}
	if r := Once(ctx, env, scenario.Check{ID: "a", Type: scenario.CheckHTTP, Path: "/", Body: "orders"}); !r.Passed {
		t.Fatalf("body should match: %+v", r)
	}
	if r := Once(ctx, env, scenario.Check{ID: "a", Type: scenario.CheckHTTP, Path: "/", Body: "missing"}); r.Passed || r.Reason != "body_mismatch" {
		t.Fatalf("want body_mismatch: %+v", r)
	}
	st.Store(500)
	if r := Once(ctx, env, scenario.Check{ID: "a", Type: scenario.CheckHTTP, Path: "/"}); r.Passed || r.Reason != "wrong_status" {
		t.Fatalf("want wrong_status: %+v", r)
	}
	if r := Once(ctx, env, scenario.Check{ID: "a", Type: scenario.CheckHTTP, Path: "/", Status: 500}); !r.Passed {
		t.Fatalf("explicit 500 should pass: %+v", r)
	}
}

func TestHTTPUnreachable(t *testing.T) {
	var st atomic.Int32
	st.Store(200)
	srv := server(&st, "")
	url := srv.URL
	srv.Close()
	r := Once(context.Background(), &Env{BaseURL: url}, scenario.Check{ID: "a", Type: scenario.CheckHTTP, Path: "/"})
	if r.Passed || r.Reason != "unreachable" {
		t.Fatalf("want unreachable: %+v", r)
	}
}

func TestCommandCheck(t *testing.T) {
	ctx := context.Background()
	c := scenario.Check{ID: "c", Type: scenario.CheckCommand, Run: "true"}
	if r := Once(ctx, &Env{}, c); r.Passed || r.Reason != "no_exec" {
		t.Fatalf("want no_exec: %+v", r)
	}
	env := &Env{Exec: func(context.Context, string) (int, string, error) { return 0, "", nil }}
	if r := Once(ctx, env, c); !r.Passed {
		t.Fatalf("%+v", r)
	}
	env.Exec = func(context.Context, string) (int, string, error) { return 2, "boom", nil }
	if r := Once(ctx, env, c); r.Passed || r.Reason != "nonzero_exit" {
		t.Fatalf("%+v", r)
	}
	env.Exec = func(context.Context, string) (int, string, error) { return 0, "", errors.New("x") }
	if r := Once(ctx, env, c); r.Passed || r.Reason != ReasonInfra {
		t.Fatalf("%+v", r)
	}
}

func TestSustainRestartsOnFlap(t *testing.T) {
	var st atomic.Int32
	st.Store(200)
	srv := server(&st, "")
	defer srv.Close()
	env := &Env{BaseURL: srv.URL, Poll: 10 * time.Millisecond}
	c := scenario.Check{ID: "s", Type: scenario.CheckHTTP, Path: "/", Sustain: dur(300 * time.Millisecond)}

	// A brief failure mid-window restarts it, so the check takes longer than
	// the sustain window alone.
	go func() {
		time.Sleep(150 * time.Millisecond)
		st.Store(500)
		time.Sleep(60 * time.Millisecond)
		st.Store(200)
	}()
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := Run(ctx, env, c)
	if !r.Passed {
		t.Fatalf("want pass: %+v", r)
	}
	if time.Since(start) < 450*time.Millisecond {
		t.Fatalf("flap did not restart the window: took %s", time.Since(start))
	}
}

func TestSustainNotReached(t *testing.T) {
	var st atomic.Int32
	st.Store(200)
	srv := server(&st, "")
	defer srv.Close()
	env := &Env{BaseURL: srv.URL, Poll: 10 * time.Millisecond}
	c := scenario.Check{ID: "s", Type: scenario.CheckHTTP, Path: "/", Sustain: dur(2 * time.Second)}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	r := Run(ctx, env, c)
	if r.Passed || r.Reason != "sustain_not_reached" {
		t.Fatalf("want sustain_not_reached: %+v", r)
	}
}

func TestEvaluateWeights(t *testing.T) {
	var st atomic.Int32
	st.Store(200)
	srv := server(&st, "ok")
	defer srv.Close()
	env := &Env{BaseURL: srv.URL}
	cs := []scenario.Check{
		{ID: "good", Type: scenario.CheckHTTP, Path: "/", Weight: 3},
		{ID: "bad", Type: scenario.CheckHTTP, Path: "/", Body: "nope", Weight: 1},
	}
	v := Evaluate(context.Background(), env, cs)
	if v.Passed {
		t.Fatal("one failed check must fail the verdict")
	}
	if v.Score != 75 {
		t.Fatalf("score = %v, want 75", v.Score)
	}
	if v := Evaluate(context.Background(), env, nil); v.Passed {
		t.Fatal("no checks must not pass")
	}
}

func TestInfraErrorIsReportedOnVerdict(t *testing.T) {
	env := &Env{Exec: func(context.Context, string) (int, string, error) { return 0, "", errors.New("docker gone") }}
	v := Evaluate(context.Background(), env, []scenario.Check{{ID: "c", Type: scenario.CheckCommand, Run: "true"}})
	if v.Passed || len(v.Infra) != 1 {
		t.Fatalf("%+v", v)
	}
	env.Exec = func(context.Context, string) (int, string, error) { return 2, "x", nil }
	if v := Evaluate(context.Background(), env, []scenario.Check{{ID: "c", Type: scenario.CheckCommand, Run: "true"}}); len(v.Infra) != 0 {
		t.Fatalf("a non-zero exit is not infra: %+v", v)
	}
}

func TestStoppedHookSkipsRequestAndSeparatesInfra(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hit = true }))
	defer srv.Close()
	c := scenario.Check{ID: "h", Type: scenario.CheckHTTP, Path: "/"}
	env := &Env{BaseURL: srv.URL, Stopped: func(context.Context) (string, bool, error) { return "app container not running", true, nil }}
	r := Once(context.Background(), env, c)
	if r.Passed || r.Reason != ReasonNotRunning || hit {
		t.Fatalf("stopped: %+v hit=%v", r, hit)
	}
	env.Stopped = func(context.Context) (string, bool, error) { return "", false, errors.New("docker gone") }
	if r := Once(context.Background(), env, c); r.Reason != ReasonInfra {
		t.Fatalf("unknown state is infra: %+v", r)
	}
	env.Stopped = func(context.Context) (string, bool, error) { return "", false, nil }
	if r := Once(context.Background(), env, c); !r.Passed || !hit {
		t.Fatalf("running app is checked normally: %+v", r)
	}
}
func TestHiddenCheckResolvesOnlyExplicitService(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer api.Close()
	db := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("preserved")) }))
	defer db.Close()
	env := &Env{BaseURL: api.URL, Resolve: func(id string) (*Env, error) {
		if id == "db" {
			return &Env{BaseURL: db.URL}, nil
		}
		return nil, fmt.Errorf("missing")
	}}
	r := Once(context.Background(), env, scenario.Check{ID: "data", Target: "db", Type: scenario.CheckHTTP, Path: "/", Body: "preserved"})
	if !r.Passed {
		t.Fatal(r)
	}
	r = Once(context.Background(), env, scenario.Check{ID: "data", Target: "outside", Type: scenario.CheckHTTP, Path: "/"})
	if r.Reason != ReasonInfra {
		t.Fatal(r)
	}
	r = Once(context.Background(), env, scenario.Check{ID: "api", Type: scenario.CheckHTTP, Path: "/"})
	if r.Passed {
		t.Fatal("implicit primary changed")
	}
}
func TestHiddenOracleDoesNotFollowExternalRedirect(t *testing.T) {
	hits := 0
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++; w.Write([]byte("secret")) }))
	defer outside.Close()
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, outside.URL, 302) }))
	defer app.Close()
	r := Once(context.Background(), &Env{BaseURL: app.URL}, scenario.Check{ID: "hidden", Type: scenario.CheckHTTP, Path: "/"})
	if r.Passed || hits != 0 {
		t.Fatal(r, hits)
	}
}

func TestIndependentJSONDataChecksCannotPassOnSubstringAlone(t *testing.T) {
	body := `[{"id":1,"value":"seed-v1"},{"id":2,"value":"changed"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
	defer srv.Close()
	env := &Env{BaseURL: srv.URL}
	expected := `[{"id":1,"value":"seed-v1"},{"id":2,"value":"second"}]`
	c := scenario.Check{ID: "data", Type: scenario.CheckHTTP, Path: "/", JSONRecords: &scenario.JSONRecords{Keys: []string{"id"}, Expected: expected}}
	if r := Once(context.Background(), env, c); r.Passed || r.Reason != "records_mismatch" || strings.Contains(r.Detail, "second") {
		t.Fatal(r)
	}
	body = expected
	if r := Once(context.Background(), env, c); !r.Passed {
		t.Fatal(r)
	}
	c.JSONRecords = nil
	c.JSONEquals = `{"count":2}`
	body = `{"count":2.0}`
	if r := Once(context.Background(), env, c); !r.Passed {
		t.Fatal(r)
	}
	body = `{"count":2,"count":2}`
	if r := Once(context.Background(), env, c); r.Passed {
		t.Fatal(r)
	}
}
func TestOversizedBodyNeverPassesTruncatedPrefix(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "seed"+strings.Repeat("x", 1<<20)) }))
	defer srv.Close()
	r := Once(context.Background(), &Env{BaseURL: srv.URL}, scenario.Check{ID: "data", Type: scenario.CheckHTTP, Path: "/", Body: "seed"})
	if r.Passed || r.Reason != "body_oversized" {
		t.Fatal(r)
	}
}

func TestHTTPMaxElapsedIsIndependentOfStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(30 * time.Millisecond); w.WriteHeader(200) }))
	defer srv.Close()
	c := scenario.Check{ID: "latency", Type: scenario.CheckHTTP, Path: "/", MaxElapsed: scenario.Duration{Duration: 10 * time.Millisecond}}
	v := Once(context.Background(), &Env{BaseURL: srv.URL}, c)
	if v.Passed || v.Reason != "elapsed_exceeded" {
		t.Fatal(v)
	}
	c.MaxElapsed.Duration = 100 * time.Millisecond
	if v = Once(context.Background(), &Env{BaseURL: srv.URL}, c); !v.Passed {
		t.Fatal(v)
	}
}

func TestSustainedInfrastructureUnknownStopsWithoutRetry(t *testing.T) {
	calls := 0
	env := &Env{Poll: time.Millisecond, Stopped: func(context.Context) (string, bool, error) {
		calls++
		if calls == 1 {
			return "", false, errors.New("daemon observation lost")
		}
		return "", false, nil
	}, Exec: func(context.Context, string) (int, string, error) {
		t.Fatal("exec after unknown state")
		return 0, "", nil
	}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	v := Evaluate(ctx, env, []scenario.Check{{ID: "sustained", Type: scenario.CheckCommand, Run: "true", Sustain: dur(10 * time.Millisecond)}})
	if v.Passed || len(v.Infra) != 1 || calls != 1 || v.Results[0].Reason != ReasonInfra {
		t.Fatalf("unknown evidence erased/retried: %+v calls%d", v, calls)
	}
}
func TestSustainedExecTransportUnknownStopsEvenAfterPassingSample(t *testing.T) {
	calls := 0
	env := &Env{Poll: time.Millisecond, Exec: func(context.Context, string) (int, string, error) {
		calls++
		if calls == 2 {
			return 0, "", errors.New("transport lost")
		}
		return 0, "", nil
	}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	r := Run(ctx, env, scenario.Check{ID: "sustained", Type: scenario.CheckCommand, Run: "true", Sustain: dur(20 * time.Millisecond)})
	if r.Passed || r.Reason != ReasonInfra || calls != 2 {
		t.Fatalf("transport unknown erased: %+v calls%d", r, calls)
	}
}
