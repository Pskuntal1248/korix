package llmbroker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtendedNativeEnvelopeOptInAndExactBounds(t *testing.T) {
	t.Setenv("KORIX_NATIVE_FAKE", "fake")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":"","tool_calls":[{"id":"one","type":"function","function":{"name":"submit","arguments":"{}"}}]}}],"usage":{"cost":0.0001,"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	defer srv.Close()
	encode := func(n int) string {
		b, _ := json.Marshal([]Message{{Role: "user", Content: strings.Repeat("x", n)}})
		return string(b)
	}
	c := nativeConfig(srv.URL)
	c.InPerM = .001
	c.OutPerM = .001
	b, _ := New(c)
	if _, e := b.CompleteNative(context.Background(), encode(16385)); e == nil {
		t.Fatal("legacy limit silently raised")
	}
	c.ExtendedNative = true
	b, _ = New(c)
	if _, e := b.CompleteNative(context.Background(), encode(65536)); e != nil {
		t.Fatal(e)
	}
	before := hits
	for _, raw := range []string{encode(65537), strings.Repeat("x", 131073)} {
		if _, e := b.CompleteNative(context.Background(), raw); e == nil {
			t.Fatal("oversize accepted")
		}
	}
	if hits != before {
		t.Fatal("rejected input contacted provider")
	}
	// No financial cap growth: valid larger prompt can still be unaffordable.
	c.InPerM = 10
	c.MaxRunUSD = .001
	b, _ = New(c)
	if _, e := b.CompleteNative(context.Background(), encode(25000)); e != ErrCostCap {
		t.Fatal(e)
	}
	if hits != before {
		t.Fatal("unaffordable request sent")
	}
}

func TestExactSerializedNativeCapIncludesWrapperAndSchemas(t *testing.T) {
	t.Setenv("KORIX_NATIVE_FAKE", "fake")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer srv.Close()
	c := nativeConfig(srv.URL)
	c.ExtendedNative = true
	c.Model = strings.Repeat("x", 256<<10)
	c.MaxRunUSD = 5
	b, e := New(c)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.CompleteNative(context.Background(), `[{"role":"user","content":"small history"}]`); e == nil || !strings.Contains(e.Error(), "256KiB") {
		t.Fatal(e)
	}
	if hits != 0 || b.calls != 0 {
		t.Fatal("oversize serialized request contacted provider")
	}
}
