package dockerbackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
)

const stoppedRun = "unit-test-run-0001"

var (
	stoppedImage = "sha256:" + strings.Repeat("b0", 32)
	stoppedID    = strings.Repeat("a1", 32)
)

func stateJSON(running bool, status string, code int) string {
	return fmt.Sprintf(`{"id":%q,"image":%q,"labels":{"korix.managed":"true","korix.role":"app","korix.run":%q},"running":%t,"status":%q,"exit_code":%d}`, stoppedID, stoppedImage, stoppedRun, running, status, code)
}

// eofApp accepts a connection, reads the request and closes without replying:
// what a Docker Desktop published port does for a dead (or merely flaky) app.
func eofApp(t *testing.T, requests *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		conn.Close()
	}))
	t.Cleanup(srv.Close)
	return srv
}

func stoppedBackend(base string, reader func(context.Context, ...string) (string, error)) *Backend {
	b := &Backend{RunID: stoppedRun, name: "korix-app-" + stoppedRun, ResourceReader: reader}
	b.cur.Image = stoppedImage
	b.setEnv(&checks.Env{BaseURL: base})
	return b
}

func TestHTTPGetConnectionFailureOnVerifiedStoppedAppIsNonHTTPObservation(t *testing.T) {
	for _, c := range []struct {
		status string
		code   int
	}{{"exited", 137}, {"exited", 0}, {"exited", 255}, {"dead", 1}} {
		t.Run(fmt.Sprint(c.status, c.code), func(t *testing.T) {
			var requests atomic.Int32
			srv := eofApp(t, &requests)
			var seen []string
			b := stoppedBackend(srv.URL, func(_ context.Context, a ...string) (string, error) {
				seen = a
				return stateJSON(false, c.status, c.code) + "\n", nil
			})
			out, err := b.HTTPGet(context.Background(), "/records")
			want := fmt.Sprintf(`{"kind":"app_state","reason":"app_not_running","running":false,"state":%q,"exit_code":%d}`, c.status, c.code)
			if err != nil || out != want {
				t.Fatalf("%q %v", out, err)
			}
			if strings.Contains(out, "status\"") || strings.Contains(out, "body") || strings.Contains(out, "healthy") {
				t.Fatal("observation looks like an HTTP result", out)
			}
			if requests.Load() != 1 {
				t.Fatalf("HTTP request retried: %d", requests.Load())
			}
			if len(seen) != 5 || seen[0] != "container" || seen[1] != "inspect" || seen[3] != dockercli.AppStateFormat || seen[4] != b.name {
				t.Fatal("not the fixed bounded projection", seen)
			}
		})
	}
}

func TestHTTPGetRunningOrUnverifiedAppConnectionFailureStillStops(t *testing.T) {
	good := stateJSON(false, "exited", 137)
	replace := func(old, new string) string { return strings.Replace(good, old, new, 1) }
	cases := map[string]func(context.Context, ...string) (string, error){
		"running EOF":        func(context.Context, ...string) (string, error) { return stateJSON(true, "running", 0), nil },
		"created":            func(context.Context, ...string) (string, error) { return stateJSON(false, "created", 0), nil },
		"restarting":         func(context.Context, ...string) (string, error) { return stateJSON(true, "restarting", 0), nil },
		"paused":             func(context.Context, ...string) (string, error) { return stateJSON(true, "paused", 0), nil },
		"removing":           func(context.Context, ...string) (string, error) { return stateJSON(false, "removing", 0), nil },
		"unknown state":      func(context.Context, ...string) (string, error) { return stateJSON(false, "teleporting", 0), nil },
		"incoherent running": func(context.Context, ...string) (string, error) { return stateJSON(true, "exited", 137), nil },
		"inspect failure":    func(context.Context, ...string) (string, error) { return "", errors.New("daemon unavailable") },
		"wrong run":          func(context.Context, ...string) (string, error) { return replace(stoppedRun, "other-run-0000002"), nil },
		"wrong image": func(context.Context, ...string) (string, error) {
			return replace(stoppedImage, "sha256:"+strings.Repeat("c", 64)), nil
		},
		"short id":      func(context.Context, ...string) (string, error) { return replace(stoppedID, stoppedID[:63]), nil },
		"missing field": func(context.Context, ...string) (string, error) { return replace(`"status":"exited",`, ""), nil },
		"null field": func(context.Context, ...string) (string, error) {
			return replace(`"running":false`, `"running":null`), nil
		},
		"duplicate field": func(context.Context, ...string) (string, error) {
			return replace(`"running":false`, `"running":false,"running":false`), nil
		},
		"case alias": func(context.Context, ...string) (string, error) {
			return replace(`"running":false`, `"running":false,"Running":false`), nil
		},
		"trailing JSON": func(context.Context, ...string) (string, error) { return good + "{}", nil },
		"oversized":     func(context.Context, ...string) (string, error) { return good + strings.Repeat(" ", 8192), nil },
		"invalid exit code": func(context.Context, ...string) (string, error) {
			return replace(`"exit_code":137`, `"exit_code":256`), nil
		},
		"not the required label": func(context.Context, ...string) (string, error) {
			return replace(`"korix.role":"app"`, `"korix.role":"agent"`), nil
		},
	}
	for name, reader := range cases {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			srv := eofApp(t, &requests)
			out, err := stoppedBackend(srv.URL, reader).HTTPGet(context.Background(), "/records")
			if err == nil || out != "" {
				t.Fatalf("converted to an observation: %q %v", out, err)
			}
			if requests.Load() != 1 {
				t.Fatalf("HTTP request retried: %d", requests.Load())
			}
		})
	}
}

func TestHTTPGetFallsBackToExecOnlyWhenNoResourceReader(t *testing.T) {
	var requests atomic.Int32
	srv := eofApp(t, &requests)
	var readerCalls, execCalls int
	b := stoppedBackend(srv.URL, func(context.Context, ...string) (string, error) {
		readerCalls++
		return stateJSON(false, "exited", 137), nil
	})
	b.Exec = func(context.Context, ...string) (string, error) {
		execCalls++
		return stateJSON(false, "exited", 1), nil
	}
	if out, err := b.HTTPGet(context.Background(), "/"); err != nil || !strings.Contains(out, `"exit_code":137`) || readerCalls != 1 || execCalls != 0 {
		t.Fatal(out, err, readerCalls, execCalls)
	}
	b.ResourceReader = nil
	if out, err := b.HTTPGet(context.Background(), "/"); err != nil || !strings.Contains(out, `"exit_code":1`) || execCalls != 1 {
		t.Fatal(out, err, execCalls)
	}
	b.Exec = nil
	if out, err := b.HTTPGet(context.Background(), "/"); err == nil || out != "" {
		t.Fatal("no reader at all must stay an error", out, err)
	}
}

func TestHTTPGetCancellationNeverBecomesStoppedObservation(t *testing.T) {
	t.Run("before request", func(t *testing.T) {
		var requests atomic.Int32
		srv := eofApp(t, &requests)
		inspected := false
		b := stoppedBackend(srv.URL, func(context.Context, ...string) (string, error) {
			inspected = true
			return stateJSON(false, "exited", 137), nil
		})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if out, err := b.HTTPGet(ctx, "/"); err == nil || out != "" || inspected {
			t.Fatal(out, err, inspected)
		}
	})
	t.Run("during inspect", func(t *testing.T) {
		var requests atomic.Int32
		srv := eofApp(t, &requests)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		b := stoppedBackend(srv.URL, func(context.Context, ...string) (string, error) {
			cancel() // the inspect itself returns a perfectly valid stopped answer
			return stateJSON(false, "exited", 137), nil
		})
		if out, err := b.HTTPGet(ctx, "/"); err == nil || out != "" {
			t.Fatalf("answer after cancellation was used: %q %v", out, err)
		}
		if requests.Load() != 1 {
			t.Fatal("retried", requests.Load())
		}
	})
	t.Run("deadline while request in flight", func(t *testing.T) {
		release := make(chan struct{})
		slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
		defer slow.Close()
		defer close(release)
		inspected := false
		b := stoppedBackend(slow.URL, func(context.Context, ...string) (string, error) {
			inspected = true
			return stateJSON(false, "exited", 137), nil
		})
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		if out, err := b.HTTPGet(ctx, "/"); err == nil || out != "" || inspected {
			t.Fatal(out, err, inspected)
		}
	})
}

func TestHTTPGetKeepsResponsesAndBodyErrorsOutOfStoppedConversion(t *testing.T) {
	inspected := false
	reader := func(context.Context, ...string) (string, error) {
		inspected = true
		return stateJSON(false, "exited", 137), nil
	}
	t.Run("gateway error response is returned unchanged", func(t *testing.T) {
		var requests atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusBadGateway)
			io.WriteString(w, "upstream gone")
		}))
		defer srv.Close()
		out, err := stoppedBackend(srv.URL, reader).HTTPGet(context.Background(), "/")
		if err != nil || !strings.Contains(out, `"status":502`) || !strings.Contains(out, "upstream gone") || inspected || requests.Load() != 1 {
			t.Fatal(out, err, inspected, requests.Load())
		}
	})
	t.Run("partial body error", func(t *testing.T) {
		var requests atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 100\r\nConnection: close\r\n\r\npartial")
			buf.Flush()
			conn.Close()
		}))
		defer srv.Close()
		out, err := stoppedBackend(srv.URL, reader).HTTPGet(context.Background(), "/")
		if err == nil || out != "" || inspected || requests.Load() != 1 {
			t.Fatalf("body-read error was converted or retried: %q %v inspected=%v requests=%d", out, err, inspected, requests.Load())
		}
	})
	t.Run("body cap and redirect restriction unchanged", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, strings.Repeat("x", 9000))
		}))
		defer srv.Close()
		out, err := stoppedBackend(srv.URL, reader).HTTPGet(context.Background(), "/")
		if err != nil || !strings.Contains(out, `"truncated":true`) || inspected {
			t.Fatal(len(out), err, inspected)
		}
	})
	t.Run("connection refused with verified stopped app", func(t *testing.T) {
		l, _ := net.Listen("tcp", "127.0.0.1:0")
		addr := l.Addr().String()
		l.Close()
		out, err := stoppedBackend("http://"+addr, reader).HTTPGet(context.Background(), "/")
		if err != nil || !strings.Contains(out, `"kind":"app_state"`) {
			t.Fatal(out, err)
		}
	})
}

// Backend -> actual gateway -> Python reference agent -> scripted provider.
// The stopped app is reported without an HTTP status; the agent must choose
// restart_app itself, then observe HTTP success and submit.
type restartableApp struct {
	mu        sync.Mutex
	restarted bool
	starts    int
	requests  atomic.Int32
	srv       *httptest.Server
}

func newRestartableApp(t *testing.T) *restartableApp {
	a := &restartableApp{}
	a.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.requests.Add(1)
		a.mu.Lock()
		up := a.restarted
		a.mu.Unlock()
		if !up {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		io.WriteString(w, "records ok")
	}))
	t.Cleanup(a.srv.Close)
	return a
}

func (a *restartableApp) running() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.restarted }

func runReferenceAgent(t *testing.T, app *restartableApp, state func() string, tools []string, script func(n int32, req map[string]any) (string, string)) (hits int32, agentErr error, stderr string, server *gateway.Server, provider []map[string]any) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	var count atomic.Int32
	var mu sync.Mutex
	var requests []map[string]any
	prov := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := count.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		json.Unmarshal(raw, &req)
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		tool, args := script(n, req)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": fmt.Sprint(n), "type": "function", "function": map[string]any{"name": tool, "arguments": args}}}}}}, "usage": map[string]any{"cost": .0001, "prompt_tokens": 10, "completion_tokens": 5}})
	}))
	defer prov.Close()
	broker, err := llmbroker.New(llmbroker.Config{ResolvedKey: "fake-controller-only", KeyEnv: "KORIX_FAKE_KEY", Endpoint: prov.URL, Model: "fake-fixed-model", AllowLoopbackHTTP: true, InPerM: 1, OutPerM: 1, MaxRunUSD: .05, MaxTokens: 100, ToolNames: tools})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	budget, err := experiment.OpenPersistedLedger("stopped-exp", experiment.Budget{MaxUSD: .05, MaxCalls: 6, MaxTokens: 20000, MaxSteps: 20, MaxSeconds: 30}, time.Now(), filepath.Join(dir, "budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	broker.SetExperimentLedger(budget, "attempt-1")
	catalogTools, err := llmbroker.MCPTools(tools)
	if err != nil {
		t.Fatal(err)
	}
	rawCatalog, _ := json.Marshal(catalogTools)
	catalog := filepath.Join(dir, "tools.json")
	os.WriteFile(catalog, rawCatalog, 0600)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-m", "korix_adapter.supervisor", "--timeout", "12", "--", "python3", "-m", "korix_adapter.native", "--catalog", catalog, "--max-steps", "6")
	cmd.Env = append(os.Environ(), "KORIX_TASK=The app is not answering. Observe it, repair it with scoped tools and submit.")
	cmd.Dir = filepath.Join("..", "..", "agents")
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	var errBuf strings.Builder
	cmd.Stderr = &errBuf

	b := &Backend{RunID: stoppedRun, name: "korix-app-" + stoppedRun}
	b.cur.Image = stoppedImage
	b.setEnv(&checks.Env{BaseURL: app.srv.URL})
	b.ResourceReader = func(context.Context, ...string) (string, error) { return state(), nil }
	b.Exec = func(_ context.Context, a ...string) (string, error) {
		switch a[0] {
		case "inspect": // RestartApp's own running-state read
			return fmt.Sprintf(`[{"State":{"Running":%v,"Status":"running"}}]`, app.running()), nil
		case "start", "restart":
			app.mu.Lock()
			app.restarted = true
			app.starts++
			app.mu.Unlock()
			return "", nil
		}
		t.Errorf("unexpected docker call %v", a)
		return "", nil
	}
	b.PortResolver = func(context.Context) (string, error) { return strings.TrimPrefix(app.srv.URL, "http://"), nil }

	policyTools := append([]string{"llm"}, tools...)
	policy, err := gateway.NewPolicy(policyTools, nil, gateway.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	server = &gateway.Server{Policy: policy, Broker: broker, Ledger: budget, Exec: b, VisibleEnv: map[string]bool{}}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { defer in.Close(); done <- server.ServeStream(ctx, out, in) }()
	agentErr = cmd.Wait()
	<-done
	mu.Lock()
	defer mu.Unlock()
	return count.Load(), agentErr, errBuf.String(), server, requests
}

func lastToolContent(req map[string]any) string {
	messages, _ := req["messages"].([]any)
	if len(messages) == 0 {
		return ""
	}
	last, _ := messages[len(messages)-1].(map[string]any)
	s, _ := last["content"].(string)
	return s
}

func TestStoppedAppObservationThenExplicitRestartThroughGatewayAndPythonAgent(t *testing.T) {
	app := newRestartableApp(t)
	tools := []string{"http_get", "restart_app", "submit"}
	hits, err, stderr, server, reqs := runReferenceAgent(t, app, func() string {
		if app.running() {
			return stateJSON(true, "running", 0)
		}
		return stateJSON(false, "exited", 137)
	}, tools, func(n int32, req map[string]any) (string, string) {
		switch n {
		case 1:
			return "http_get", `{"path":"/records"}`
		case 2:
			if !strings.Contains(lastToolContent(req), `"kind":"app_state"`) || !strings.Contains(lastToolContent(req), `"exit_code":137`) {
				t.Errorf("agent was not given the stopped observation: %s", lastToolContent(req))
			}
			if app.starts != 0 {
				t.Error("restart happened before the agent chose it")
			}
			return "restart_app", `{}`
		case 3:
			return "http_get", `{"path":"/records"}`
		}
		if !strings.Contains(lastToolContent(req), `"status":200`) || !strings.Contains(lastToolContent(req), "records ok") {
			t.Errorf("HTTP success not observed after restart: %s", lastToolContent(req))
		}
		return "submit", `{}`
	})
	if err != nil {
		t.Fatal(err, stderr)
	}
	if hits != 4 || app.starts != 1 || !server.Submitted() || len(reqs) != 4 {
		t.Fatal("unexpected flow", hits, app.starts, server.Submitted())
	}
	if app.requests.Load() != 2 {
		t.Fatalf("expected exactly one failed and one successful HTTP request, got %d", app.requests.Load())
	}
}

func TestRunningEOFOrUnverifiedStateStopsBeforeRestartThroughGatewayAndPythonAgent(t *testing.T) {
	for name, state := range map[string]string{
		"running EOF":      stateJSON(true, "running", 0),
		"unverified state": "No such container",
		"wrong image":      strings.Replace(stateJSON(false, "exited", 137), stoppedImage, "sha256:"+strings.Repeat("c", 64), 1),
	} {
		t.Run(name, func(t *testing.T) {
			app := newRestartableApp(t)
			hits, err, _, server, _ := runReferenceAgent(t, app, func() string { return state }, []string{"http_get", "restart_app", "submit"}, func(n int32, req map[string]any) (string, string) {
				if n == 1 {
					return "http_get", `{"path":"/records"}`
				}
				t.Errorf("agent continued after an unverified failure (call %d)", n)
				return "restart_app", `{}`
			})
			if err == nil {
				t.Fatal("agent must stop with an error")
			}
			if hits != 1 || app.starts != 0 || server.Submitted() || app.requests.Load() != 1 {
				t.Fatal("run did not stop before restart", hits, app.starts, server.Submitted(), app.requests.Load())
			}
		})
	}
}
