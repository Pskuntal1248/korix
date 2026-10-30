package llmbroker

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func cfg(u string) Config {
	return Config{Endpoint: u, Model: "m", KeyEnv: "KORIX_TEST_KEY", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: 1}
}

func TestCompleteSendsPinnedModelAndKeyAndBoundsReply(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k-123")
	var auth, body string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		b := make([]byte, 1000)
		n, _ := r.Body.Read(b)
		body = string(b[:n])
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"` + strings.Repeat("a", 100) + `"}}],"usage":{"cost":0.001}}`))
	}))
	defer ts.Close()
	c := cfg(ts.URL)
	c.MaxReply = 10
	b, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	out, err := b.Complete(context.Background(), "hi")
	if err != nil || len(out) != 10 {
		t.Fatalf("%q %v", out, err)
	}
	if auth != "Bearer k-123" || !strings.Contains(body, `"model":"m"`) || !strings.Contains(body, `"stream":false`) {
		t.Fatalf("auth %q body %q", auth, body)
	}
}

func TestRedirectIsNotFollowedAndKeyNotInErrors(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k-secret-999")
	other := false
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { other = true }))
	defer evil.Close()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL, http.StatusFound)
	}))
	defer ts.Close()
	b, _ := New(cfg(ts.URL))
	_, err := b.Complete(context.Background(), "hi")
	if err == nil || other || strings.Contains(err.Error(), "k-secret-999") {
		t.Fatalf("err %v followed %v", err, other)
	}
}

func TestProviderErrorBodyIsNotEchoed(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		w.Write([]byte("quota detail for account X"))
	}))
	defer ts.Close()
	b, _ := New(cfg(ts.URL))
	_, err := b.Complete(context.Background(), "hi")
	if err == nil || strings.Contains(err.Error(), "account X") || !strings.Contains(err.Error(), "429") {
		t.Fatalf("%v", err)
	}
}

func TestNewRefusesUnsafeConfig(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	for name, c := range map[string]Config{
		"http remote":  {Endpoint: "http://example.com/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY", InPerM: 1, OutPerM: 1, MaxRunUSD: 1},
		"http no flag": {Endpoint: "http://127.0.0.1:1/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY", InPerM: 1, OutPerM: 1, MaxRunUSD: 1},
		"creds in url": {Endpoint: "https://u:p@example.com/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY", InPerM: 1, OutPerM: 1, MaxRunUSD: 1},
		"no model":     {Endpoint: "https://example.com/v1", KeyEnv: "KORIX_TEST_KEY", InPerM: 1, OutPerM: 1, MaxRunUSD: 1},
		"empty key":    {Endpoint: "https://example.com/v1", Model: "m", KeyEnv: "KORIX_UNSET_X", InPerM: 1, OutPerM: 1, MaxRunUSD: 1},
		"no prices":    {Endpoint: "https://example.com/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY", MaxRunUSD: 1},
		"no cap":       {Endpoint: "https://example.com/v1", Model: "m", KeyEnv: "KORIX_TEST_KEY", InPerM: 1, OutPerM: 1},
	} {
		if _, err := New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func costServer(t *testing.T, usage string, hits *int, body *string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		b := make([]byte, 2000)
		n, _ := r.Body.Read(b)
		*body = string(b[:n])
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]` + usage + `}`))
	}))
}

func TestCapRefusesBeforeSendingAndReconcilesActualCost(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	hits, body := 0, ""
	ts := costServer(t, `,"usage":{"cost":0.004}`, &hits, &body)
	defer ts.Close()
	c := cfg(ts.URL)
	c.MaxTokens, c.InPerM, c.OutPerM = 100, 10, 10 // worst case ~ (256+100)*10/1e6 = 0.00356
	c.MaxRunUSD = 0.011
	b, _ := New(c)
	for i := 0; i < 2; i++ { // spent 0.004 then 0.008; third worst case 0.008+0.00356 > 0.009
		if _, err := b.Complete(context.Background(), ""); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if _, err := b.Complete(context.Background(), ""); !errors.Is(err, ErrCostCap) || hits != 2 {
		t.Fatalf("err %v hits %d (the capped call must not be sent)", err, hits)
	}
	if got := b.Spent(); got < 0.0079 || got > 0.0081 {
		t.Fatalf("spent %v", got)
	}
}

func TestMissingCostFailsClosedAndStopsLaterCalls(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	hits, body := 0, ""
	ts := costServer(t, ``, &hits, &body)
	defer ts.Close()
	b, _ := New(cfg(ts.URL))
	if _, err := b.Complete(context.Background(), "hi"); err == nil {
		t.Fatal("a reply with no cost was accepted")
	}
	if _, err := b.Complete(context.Background(), "hi"); err == nil || hits != 1 {
		t.Fatalf("later call went out: err %v hits %d", err, hits)
	}
}

func TestEveryRequestDeniesDataCollectionAndCarriesPriceCeiling(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	hits, body := 0, ""
	ts := costServer(t, `,"usage":{"cost":0.001}`, &hits, &body)
	defer ts.Close()
	c := cfg(ts.URL)
	c.InPerM, c.OutPerM = 0.1, 0.4
	b, _ := New(c)
	if _, err := b.Complete(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"data_collection":"deny"`, `"max_price":{"prompt":"0.1","completion":"0.4","request":"0"}`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, `"order"`) || strings.Contains(body, "allow_fallbacks") {
		t.Errorf("no provider was pinned but order/fallbacks were sent: %s", body)
	}
}

func TestProviderIsPinnedWithNoFallbacks(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "k")
	hits, body := 0, ""
	ts := costServer(t, `,"usage":{"cost":0.001}`, &hits, &body)
	defer ts.Close()
	c := cfg(ts.URL)
	c.Provider = "deepinfra"
	b, _ := New(c)
	if _, err := b.Complete(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"order":["deepinfra"]`, `"allow_fallbacks":false`, `"data_collection":"deny"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s: %s", want, body)
		}
	}
}
func TestHTTPFailureUsageIsUnknownNotZeroComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	defer srv.Close()
	t.Setenv("TEST_LLM_KEY", "fake")
	b, e := New(Config{Endpoint: srv.URL, Model: "fake", KeyEnv: "TEST_LLM_KEY", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Complete(context.Background(), "test"); e == nil {
		t.Fatal("expected provider error")
	}
	u := b.Usage()
	if u.Calls != 1 || u.CostComplete || u.ReportedUSD != 0 {
		t.Fatal(u)
	}
	if _, e = b.Complete(context.Background(), "test"); e == nil || b.Usage().Calls != 1 {
		t.Fatal("retried unknown charge")
	}
}

func TestNewRefusesNonFiniteFinancialBounds(t *testing.T) {
	t.Setenv("KORIX_TEST_KEY", "local-fixture-key")
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, field := range []string{"input", "output", "cap"} {
			c := cfg("https://provider.invalid/chat")
			switch field {
			case "input":
				c.InPerM = value
			case "output":
				c.OutPerM = value
			case "cap":
				c.MaxRunUSD = value
			}
			if _, err := New(c); err == nil {
				t.Fatalf("accepted non-finite %s", field)
			}
		}
	}
}
