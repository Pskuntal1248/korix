package llmbroker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvFilePrecedenceAndNoExport(t *testing.T) {
	const name = "KORIX_TEST_FILE_KEY"
	t.Setenv(name, "")
	p := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(p, []byte(name+"=file-only"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Endpoint: "https://example.invalid", Model: "placeholder", KeyEnv: name, KeyFile: p, InPerM: 1, OutPerM: 1, MaxRunUSD: .05}
	b, err := New(cfg)
	if err != nil || b.key != "file-only" {
		t.Fatal("file key was not loaded")
	}
	if os.Getenv(name) != "" {
		t.Fatal("file key was exported")
	}
	t.Setenv(name, "export-wins")
	cfg.KeyFile = "missing-file"
	b, err = New(cfg)
	if err != nil || b.key != "export-wins" {
		t.Fatal("export must take precedence without opening file")
	}
}
func TestReasoningNoneRequest(t *testing.T) {
	t.Setenv("KORIX_TEST_REASONING_KEY", "fake")
	for _, effort := range []string{"", "none"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if effort == "" && body["reasoning"] != nil {
				t.Error("default must omit reasoning")
			}
			var providerBody struct {
				Require bool `json:"require_parameters"`
			}
			_ = json.Unmarshal(body["provider"], &providerBody)
			if providerBody.Require != (effort == "none") {
				t.Error("reasoning must require parameter support")
			}
			if effort == "none" && string(body["reasoning"]) != `{"effort":"none"}` {
				t.Error("thinking-off request missing")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}],"usage":{"cost":0}}`))
		}))
		b, err := New(Config{Endpoint: srv.URL, Model: "fake", KeyEnv: "KORIX_TEST_REASONING_KEY", ReasoningEffort: effort, AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = b.Complete(context.Background(), "test"); err != nil {
			t.Fatal(err)
		}
		srv.Close()
	}
}

func TestPreflightedKeyCannotBeReplacedByEnvOrFile(t *testing.T) {
	t.Setenv("KORIX_BOUND_KEY", "unverified-replacement")
	c := Config{Endpoint: "https://example.invalid", Model: "synthetic", KeyEnv: "KORIX_BOUND_KEY", KeyFile: "missing", ResolvedKey: "preflighted-synthetic", InPerM: 1, OutPerM: 1, MaxRunUSD: .05}
	b, e := New(c)
	if e != nil || b.key != "preflighted-synthetic" {
		t.Fatal("preflighted identity replaced", e)
	}
	raw, e := json.Marshal(c)
	if e != nil || strings.Contains(string(raw), "preflighted-synthetic") {
		t.Fatal("credential serialized", e)
	}
}
