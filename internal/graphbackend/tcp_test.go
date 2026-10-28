package graphbackend

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTCPDependencySharedLifecycleActualOperation(t *testing.T) {
	root, _ := fixture(t, strings.Replace(model, "x-korix-readiness: /health\n    volumes:", "x-korix-readiness-tcp: true\n    volumes:", 1))
	var running atomic.Bool
	running.Store(true)
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	go func() {
		for {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			if running.Load() {
				fmt.Fprint(c, "durable-value")
			}
			c.Close()
		}
	}()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			return
		}
		c, e := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
		if e != nil {
			w.WriteHeader(502)
			return
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(time.Second))
		buf := make([]byte, 64)
		n, e := c.Read(buf)
		if e != nil || n == 0 {
			w.WriteHeader(502)
			return
		}
		w.Write(buf[:n])
	}))
	defer api.Close()
	b := NewOS("run-tcp-dependency", root, pol())
	probes := 0
	b.Exec = func(c context.Context, a ...string) (string, error) {
		switch a[0] {
		case "container", "image":
			if a[1] != "inspect" {
				return "", nil
			}
			if a[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if a[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("a", 64) + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("a", 64), nil
		case "port":
			return strings.TrimPrefix(api.URL, "http://"), nil
		case "inspect":
			return fmt.Sprintf(`[{"State":{"Running":%t,"Status":"test"}}]`, !strings.HasSuffix(a[1], "-db") || running.Load()), nil
		case "kill":
			running.Store(false)
		case "start", "restart":
			running.Store(true)
		case "exec":
			probes++
			if a[1] != "korix-relay-run-tcp-dependency-db" || a[len(a)-2] != "db" || a[len(a)-1] != strconv.Itoa(8081) {
				return "", fmt.Errorf("probe escaped scope")
			}
			if !running.Load() {
				return "", &dockercli.ExitError{Code: 3}
			}
			conn, e := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
			if e != nil {
				return "", e
			}
			conn.Close()
		}
		return "", nil
	}
	raw := `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: tcp-dependency}
mode: incident_library
app: {compose: {file: compose.yaml, service: api, port: 8080}, health: {path: /health}}
incident: {id: dependency-process-crash, version: '1', target: db, expectedCheck: up}
agent: {runtime: command, entrypoint: test, tools: [service_status, restart_service, submit], allowedServices: [db]}
checks:
 - {id: up, type: http, path: /operation, bodyContains: durable-value}
 - {id: health, type: http, path: /health}
preserve: [health]
limits: {setup: 2s, agent: 2s, grade: 2s, teardown: 2s}
`
	s, e := scenario.Parse(strings.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	l, e := ledger.Open(filepath.Join(t.TempDir(), "ledger"), b.RunID)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	res, e := runner.Run(context.Background(), s, b, repairAgent(func(c context.Context) error { _, e := b.RestartService(c, "db"); return e }), l)
	if e != nil || !res.Passed || res.Preservation == nil || !res.Preservation.Passed || probes < 2 {
		t.Fatal(res, e, probes)
	}
	if _, e = b.ServiceHTTPGet(context.Background(), "db", "/"); e == nil {
		t.Fatal("TCP service offered as HTTP")
	}
}
func TestTCPPrimaryRefusedBeforeEffects(t *testing.T) {
	root, s := fixture(t, strings.Replace(model, "x-korix-readiness: /health", "x-korix-readiness-tcp: true", 1))
	b := NewOS("run-tcp-primary", root, pol())
	calls := 0
	b.Exec = func(context.Context, ...string) (string, error) { calls++; return "", nil }
	if e := b.Setup(context.Background(), s); e == nil || calls != 0 {
		t.Fatal(e, calls)
	}
}

func TestTCPProbeExitClassification(t *testing.T) {
	for _, tt := range []struct {
		e           error
		unavailable bool
	}{{nil, false}, {&dockercli.ExitError{Code: 3}, true}, {&dockercli.ExitError{Code: 3, Stderr: "Error response from daemon: stopped"}, false}, {&dockercli.ExitError{Code: 125}, false}, {fmt.Errorf("missing CLI"), false}} {
		b := NewOS("run-probe-classification", "unused", pol())
		b.Exec = func(context.Context, ...string) (string, error) { return "", tt.e }
		e := b.probeTCPService(context.Background(), "db", 6379)
		if tt.e == nil && e != nil {
			t.Fatal(e)
		}
		if tt.e != nil && e == nil {
			t.Fatal("false probe success")
		}
		if errors.Is(e, dockerbackend.TCPUnavailable()) != tt.unavailable {
			t.Fatal(tt.e, e)
		}
	}
}
