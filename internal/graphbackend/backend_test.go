package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func pol() application.Policy {
	return application.Policy{PerService: application.Resources{MemoryMiB: 1024, CPU: 2, PIDs: 256, TmpfsMiB: 128}, Total: application.Resources{MemoryMiB: 2048, CPU: 4, PIDs: 512, TmpfsMiB: 256}, Defaults: application.Resources{MemoryMiB: 256, CPU: 1, PIDs: 128, TmpfsMiB: 64}}
}

const model = `services:
  api:
    image: api:test
    expose: [8080]
    x-korix-readiness: /health
    depends_on: [db]
  db:
    image: db:test
    expose: [8081]
    x-korix-readiness: /health
    volumes: [records:/data]
volumes:
  records: {}
`

func fixture(t *testing.T, text string) (string, *scenario.Scenario) {
	t.Helper()
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "compose.yaml"), []byte(text), 0600); e != nil {
		t.Fatal(e)
	}
	s := &scenario.Scenario{App: scenario.App{Compose: &scenario.Compose{File: "compose.yaml", Service: "api", Port: 8080}, Health: scenario.Health{Path: "/health"}}}
	return root, s
}
func TestPolicyBeforeSideEffects(t *testing.T) {
	for _, bad := range []string{strings.Replace(model, "image: api:test", "image: api:test\n    privileged: true", 1), strings.Replace(model, "records:/data", "/etc:/data", 1)} {
		r, s := fixture(t, bad)
		calls := 0
		b := NewOS("run-12345678", r, pol())
		b.Exec = func(context.Context, ...string) (string, error) { calls++; return "", nil }
		if e := b.Setup(context.Background(), s); e == nil || calls != 0 {
			t.Fatal("policy not enforced before daemon", e, calls)
		}
	}
}
func TestGraphSetupOrderAndEnforcedResources(t *testing.T) {
	r, s := fixture(t, strings.Replace(model, "image: api:test", `image: api:test
    environment: {DB_HOST: "db", MODE: "safe"}`, 1))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer srv.Close()
	calls := []string{}
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if args[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if args[0] == "inspect" {
			return `[{"State":{"Running":true}}]`, nil
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	if strings.Join(b.order, ",") != "db,api" || b.Prepared == nil {
		t.Fatal(b.order)
	}
	joined := strings.Join(calls, "\n")
	for _, want := range []string{"-e DB_HOST=db", "-e MODE=safe", "--internal korix-net-run-12345678", "volume create --label korix.run=run-12345678", "--cpus 1", "--pids-limit 128", "--memory 256m", "src=korix-run-12345678-records,dst=/data", "--network-alias db"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
	if strings.Contains(joined, "compose up") {
		t.Fatal("raw compose executed")
	}
	if _, e := b.Inject(context.Background(), scenario.Fault{Target: "missing"}); e == nil {
		t.Fatal("unknown target accepted")
	}
	if b.CheckEnv() == nil {
		t.Fatal("missing primary checks")
	}
}

type repairAgent func(context.Context) error

func (a repairAgent) Run(c context.Context) error { return a(c) }

// Full shared runner path against fake Docker commands plus real local HTTP.
// This is NOT proof of container/network/volume behavior on a Docker daemon.
func TestGraphRunnerIndependentRepairAndPreservedData(t *testing.T) {
	r, _ := fixture(t, model)
	var broken atomic.Bool
	dbValue := "seed-v1"
	apiRuns, dbRuns := 0, 0
	envValue := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			return
		}
		if r.URL.Path == "/records" && broken.Load() {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, dbValue)
	}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if args[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		if args[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if args[0] == "run" {
			name := ""
			mode := "ok"
			for i, v := range args {
				if v == "--name" {
					name = args[i+1]
				}
				if v == "-e" && strings.HasPrefix(args[i+1], "APP_MODE=") {
					mode = strings.TrimPrefix(args[i+1], "APP_MODE=")
				}
			}
			if strings.HasPrefix(name, "korix-app-") && strings.HasSuffix(name, "-api") {
				apiRuns++
				envValue = mode
				broken.Store(mode != "ok")
			}
			if strings.HasPrefix(name, "korix-app-") && strings.HasSuffix(name, "-db") {
				dbRuns++
			}
			return "", nil
		}
		if args[0] == "inspect" {
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "APP_MODE="+envValue), nil
		}
		return "", nil
	}
	yaml := `apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: graph-integration}
mode: custom_fault
app:
  compose: {file: compose.yaml, service: api, port: 8080}
  health: {path: /health}
faults:
  - {id: bad, type: config_failure, target: api, expect: [up], params: {source: env, key: APP_MODE, value: broken}}
agent: {runtime: command, entrypoint: agent, tools: [get_env, set_env, submit]}
checks:
  - {id: up, type: http, path: /records, bodyContains: seed-v1}
  - {id: data, type: http, path: /preserved, bodyContains: seed-v1}
preserve: [data]
limits: {setup: 3s, agent: 3s, grade: 3s, teardown: 3s}
`
	s, e := scenario.Parse(strings.NewReader(yaml))
	if e != nil {
		t.Fatal(e)
	}
	l, e := ledger.Open(filepath.Join(t.TempDir(), "ledger.jsonl"), "run-12345678")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	result, e := runner.Run(context.Background(), s, b, repairAgent(func(c context.Context) error { _, e := b.SetEnv(c, "APP_MODE", "ok"); return e }), l)
	if e != nil || !result.Passed || !result.Scored || result.FaultManifested == nil || !*result.FaultManifested || result.Preservation == nil || !result.Preservation.Passed {
		t.Fatalf("result=%+v err=%v", result, e)
	}
	if apiRuns != 3 || dbRuns != 1 {
		t.Fatalf("api runs=%d db runs=%d; dependency must not recreate during primary repair", apiRuns, dbRuns)
	}
}

// A daemon may accept -p on internal-only network but omit actual mapping.
// Refuse direct app port lookup and require published control relay instead.
func TestInternalNetworkUsesControlRelayNotAppPublishing(t *testing.T) {
	r, s := fixture(t, model)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	calls := []string{}
	b.Exec = func(ctx context.Context, args ...string) (string, error) {
		if len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if args[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if args[0] == "port" {
			if !strings.HasPrefix(args[1], "korix-relay-") {
				return "", fmt.Errorf("No public port published for internal-only app")
			}
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if args[0] == "inspect" {
			return `[{"State":{"Running":true},"Config":{"Env":["APP_MODE=ok"]}}]`, nil
		}
		if args[0] == "run" && strings.Contains(line, "--name korix-app-") && strings.Contains(line, " -p ") {
			t.Error("app requested host publish on internal-only network")
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	if _, e := b.SetEnv(context.Background(), "APP_MODE", "ok"); e != nil {
		t.Fatal(e)
	}
	joined := strings.Join(calls, "\n")
	for _, want := range []string{"network connect korix-net-run-12345678 korix-relay-run-12345678-db", "--network korix-control-run-12345678", "--user 65534:65534", "--cap-drop ALL"} {
		if !strings.Contains(joined, want) {
			t.Fatal("missing", want)
		}
	}
}

// Recreate returns 'running' before the service listens. The graph must wait
// for declared readiness, not sample hidden preservation during startup.
func TestRecreationReadinessBarrierBeforePreservation(t *testing.T) {
	r, s := fixture(t, model)
	var ready atomic.Bool
	ready.Store(true)
	var fault atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ready.Load() {
			hj := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			conn.Close()
			return
		}
		if r.URL.Path == "/health" {
			return
		}
		if r.URL.Path == "/records" && fault.Load() {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, "seed-v1")
	}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	var wg sync.WaitGroup
	defer wg.Wait()
	recreates := 0
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if args[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		if args[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if args[0] == "inspect" {
			value := "ok"
			if fault.Load() {
				value = "broken"
			}
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "APP_MODE="+value), nil
		}
		if args[0] == "run" {
			line := strings.Join(args, " ")
			if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-api ") {
				recreates++
				if recreates > 1 {
					fault.Store(strings.Contains(line, "APP_MODE=broken"))
					ready.Store(false)
					wg.Add(1)
					go func() { defer wg.Done(); time.Sleep(100 * time.Millisecond); ready.Store(true) }()
				}
			}
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	for _, be := range b.services {
		be.Poll = 5 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	inj, e := b.Inject(ctx, scenario.Fault{Type: scenario.FaultConfigFailure, Target: "api", Params: map[string]string{"source": "env", "key": "APP_MODE", "value": "broken"}})
	if e != nil || !inj.Applied || !ready.Load() {
		t.Fatal(inj, e)
	}
	resp, e := http.Get(srv.URL + "/preserved")
	if e != nil {
		t.Fatal("preservation hit startup gap", e)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	if _, e = b.SetEnv(ctx, "APP_MODE", "ok"); e != nil || !ready.Load() {
		t.Fatal("repair returned before readiness", e)
	}
}
func TestUnknownHiddenCheckOrFaultTargetRejectedBeforeDocker(t *testing.T) {
	for _, fault := range []bool{false, true} {
		r, s := fixture(t, model)
		s.Checks = []scenario.Check{{ID: "data", Type: scenario.CheckHTTP, Target: "outside", Path: "/"}}
		if fault {
			s.Checks = nil
			s.Faults = []scenario.Fault{{ID: "f", Target: "outside", Type: scenario.FaultConfigFailure, Params: map[string]string{"key": "MODE", "value": "bad"}}}
		}
		calls := 0
		b := NewOS("run-12345678", r, pol())
		b.Exec = func(context.Context, ...string) (string, error) { calls++; return "", nil }
		if e := b.Setup(context.Background(), s); e == nil || calls != 0 {
			t.Fatal(e, calls)
		}
	}
}
func TestIndependentGraphServiceOracle(t *testing.T) {
	r, s := fixture(t, model)
	var dbHits int
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer api.Close()
	db := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { dbHits++; w.Write([]byte("durable-seed")) }))
	defer db.Close()
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(c context.Context, args ...string) (string, error) {
		if len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if args[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		if args[0] == "port" {
			if strings.Contains(args[1], "-db") {
				return strings.TrimPrefix(db.URL, "http://"), nil
			}
			return strings.TrimPrefix(api.URL, "http://"), nil
		}
		if args[0] == "inspect" {
			return `[{"State":{"Running":true}}]`, nil
		}
		return "", nil
	}
	s.Checks = []scenario.Check{{ID: "data", Target: "db", Type: scenario.CheckHTTP, Path: "/preserved", Body: "durable-seed"}}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	before := dbHits
	v := checks.Evaluate(context.Background(), b.CheckEnv(), s.Checks)
	if !v.Passed || dbHits != before+1 {
		t.Fatal(v, dbHits, before)
	}
	if _, e := b.CheckEnv().Resolve("outside"); e == nil {
		t.Fatal("unknown service reachable")
	}
}
func TestPrepareRelativeProjectRootMatchesAbsolute(t *testing.T) {
	abs, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	p := pol()
	p.TrustedLocalBuild = true
	a, e := Prepare("../..", "test/multiservice/compose.yaml", p)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Prepare(abs, "test/multiservice/compose.yaml", p)
	if e != nil || a.Application.Fingerprint != b.Application.Fingerprint {
		t.Fatal(a, b, e)
	}
}
func TestDataSeedBeforeAnyServiceAndRunOwnedNoCopy(t *testing.T) {
	r, s := fixture(t, model)
	fixtureJSON := `{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[1]]}]}`
	os.WriteFile(filepath.Join(r, "fixture.json"), []byte(fixtureJSON), 0600)
	s.App.Data = &scenario.Data{Seed: &dataseed.Config{Adapter: "sqlite-declarative-v1", Service: "db", Volume: "records", Database: "/data/records.sqlite", Fixture: "fixture.json"}}
	calls := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(ctx context.Context, args ...string) (string, error) {
		if len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect" {
			if args[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if args[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if args[0] == "volume" && args[1] == "inspect" {
			return `[{"Name":"korix-run-12345678-records","Labels":{"korix.run":"run-12345678","korix.managed":"true"}}]`, nil
		}
		if args[0] == "run" && strings.Contains(line, "korix-seed-") {
			if !strings.Contains(line, "--network none") || !strings.Contains(line, "volume-nocopy") || !strings.Contains(line, "--memory 128m") || strings.Contains(line, "run -d") {
				t.Fatal("helper isolation", line)
			}
			return `{"seeded":true,"rows":1,"integrity":"ok","content_verified":true}`, nil
		}
		if args[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if args[0] == "inspect" {
			return `[{"State":{"Running":true}}]`, nil
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	if b.DataEvidence == nil || !b.DataEvidence.Seeded || len(b.RuntimeImages()) == 0 || b.RuntimeImages()[0].Role != "data-seed" {
		t.Fatal("seed missing")
	}
	joined := strings.Join(calls, "\n")
	seed := strings.Index(joined, "run --cap-drop")
	app := strings.Index(joined, "run -d")
	if seed < 0 || app < seed {
		t.Fatal("seed must precede all service creation")
	}
}
func TestDataUnknownVolumeOrChangedFixtureNoDockerEffects(t *testing.T) {
	for _, badVolume := range []bool{false, true} {
		r, s := fixture(t, model)
		os.WriteFile(filepath.Join(r, "f.json"), []byte(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"rows","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[1]]}]}`), 0600)
		s.App.Data = &scenario.Data{Seed: &dataseed.Config{Adapter: "sqlite-declarative-v1", Service: "db", Volume: "records", Database: "/data/db.sqlite", Fixture: "f.json"}}
		if badVolume {
			s.App.Data.Seed.Volume = "outside"
		}
		calls := 0
		b := NewOS("run-12345678", r, pol())
		b.ExpectedDataSHA256 = "not-matching"
		b.Exec = func(context.Context, ...string) (string, error) { calls++; return "", nil }
		if e := b.Setup(context.Background(), s); e == nil || calls != 0 {
			t.Fatal(e, calls)
		}
	}
}

func TestSeedOwnershipAttachmentAndFailureNeverStartsApp(t *testing.T) {
	for _, mode := range []string{"wrong-label", "attached", "inspect-failed", "helper-failed", "bad-confirmation", "identity-failed", "remove-failed"} {
		t.Run(mode, func(t *testing.T) {
			r, s := fixture(t, model)
			os.WriteFile(filepath.Join(r, "f.json"), []byte(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"rows","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[1]]}]}`), 0600)
			s.App.Data = &scenario.Data{Seed: &dataseed.Config{Adapter: "sqlite-declarative-v1", Service: "db", Volume: "records", Database: "/data/db.sqlite", Fixture: "f.json"}}
			b := NewOS("run-12345678", r, pol())
			appStarted := false
			helperCalls := 0
			b.Exec = func(_ context.Context, a ...string) (string, error) {
				if len(a) > 1 && (a[0] == "container" || a[0] == "image") && a[1] == "inspect" {
					if a[3] == dockerbackend.RunningStateFormat {
						return `{"running":true}`, nil
					}
					if a[3] == dockercli.InvariantFormat {
						return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
					}
					if mode == "identity-failed" {
						return "", fmt.Errorf("unavailable")
					}
					return "sha256:" + strings.Repeat("b", 64), nil
				}
				if a[0] == "rm" && mode == "remove-failed" {
					return "", fmt.Errorf("failed removal")
				}
				if a[0] == "volume" && a[1] == "inspect" {
					if mode == "inspect-failed" {
						return "", fmt.Errorf("unavailable")
					}
					if mode == "wrong-label" {
						return `[{"Name":"korix-run-12345678-records","Labels":{"korix.run":"other","korix.managed":"true"}}]`, nil
					}
					return `[{"Name":"korix-run-12345678-records","Labels":{"korix.run":"run-12345678","korix.managed":"true"}}]`, nil
				}
				if a[0] == "ps" && mode == "attached" {
					return "existing-container", nil
				}
				if a[0] == "run" {
					if a[1] == "-d" {
						appStarted = true
					}
					helperCalls++
					if mode == "helper-failed" {
						return "", fmt.Errorf("failed")
					}
					if mode == "identity-failed" || mode == "remove-failed" {
						return `{"seeded":true,"rows":1,"integrity":"ok","content_verified":true}`, nil
					}
					return `{"seeded":true,"rows":1,"integrity":"ok"}`, nil
				}
				return "", nil
			}
			if e := b.Setup(context.Background(), s); e == nil || appStarted {
				t.Fatal(e, appStarted)
			}
			if (mode == "wrong-label" || mode == "attached" || mode == "inspect-failed") && helperCalls != 0 {
				t.Fatal("helper ran before ownership proved")
			}
			if b.DataEvidence == nil || b.DataEvidence.Seeded {
				t.Fatal("failed seed marked successful")
			}
		})
	}
}

func TestGraphProcessFaultAndRestartUseSameServiceStateAndPreserveVolumes(t *testing.T) {
	r, s := fixture(t, model)
	running := true
	events := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(_ context.Context, a ...string) (string, error) {
		if len(a) > 1 && (a[0] == "container" || a[0] == "image") && a[1] == "inspect" {
			if a[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if a[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		events = append(events, strings.Join(a, " "))
		switch a[0] {
		case "kill":
			running = false
		case "start":
			running = true
		case "inspect":
			if strings.Contains(a[1], "-api") {
				return fmt.Sprintf(`[{"State":{"Running":%v}}]`, running), nil
			}
			return `[{"State":{"Running":true}}]`, nil
		case "port":
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	events = nil
	inj, e := b.Inject(context.Background(), scenario.Fault{ID: "f", Target: "api", Type: scenario.FaultProcessKill, Params: map[string]string{"mode": "crash"}})
	if e != nil || !inj.Applied || running {
		t.Fatal(inj, e)
	}
	if _, e = b.RestartApp(context.Background()); e != nil || !running {
		t.Fatal(e)
	}
	for _, line := range events {
		if strings.HasPrefix(line, "rm ") || strings.HasPrefix(line, "volume ") || strings.Contains(line, "-db") {
			t.Fatal("unrelated service/data mutation", line)
		}
	}
}
func TestStoppedConfigGraphManifestationNotInfrastructureError(t *testing.T) {
	r, s := fixture(t, model)
	running := true
	fault := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(_ context.Context, a ...string) (string, error) {
		if len(a) > 1 && (a[0] == "container" || a[0] == "image") && a[1] == "inspect" {
			if a[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if a[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		line := strings.Join(a, " ")
		if a[0] == "run" && strings.Contains(line, "APP_MODE=broken") {
			fault = true
			running = false
		}
		if a[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if a[0] == "inspect" {
			value := "ok"
			if fault {
				value = "broken"
			}
			return fmt.Sprintf(`[{"State":{"Running":%v},"Config":{"Env":[%q]}}]`, running, "APP_MODE="+value), nil
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	inj, e := b.Inject(context.Background(), scenario.Fault{ID: "f", Target: "api", Type: scenario.FaultConfigFailure, Params: map[string]string{"key": "APP_MODE", "value": "broken"}})
	if e != nil || !inj.Applied || running {
		t.Fatal(inj, e)
	}
}

func TestDependencyStateRestartDoesNotTouchPrimaryOrVolumes(t *testing.T) {
	r, s := fixture(t, model)
	dbRunning := true
	events := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	b.Exec = func(_ context.Context, a ...string) (string, error) {
		if len(a) > 1 && (a[0] == "container" || a[0] == "image") && a[1] == "inspect" {
			if a[3] == dockerbackend.RunningStateFormat {
				return `{"running":true}`, nil
			}
			if a[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		events = append(events, strings.Join(a, " "))
		switch a[0] {
		case "kill":
			if strings.HasSuffix(a[len(a)-1], "-db") {
				dbRunning = false
			}
		case "start":
			dbRunning = true
		case "inspect":
			running := true
			if strings.HasSuffix(a[1], "-db") {
				running = dbRunning
			}
			return fmt.Sprintf(`[{"State":{"Running":%v,"Status":"exited","ExitCode":137}}]`, running), nil
		case "port":
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	events = nil
	inj, e := b.Inject(context.Background(), scenario.Fault{ID: "f", Target: "db", Type: scenario.FaultProcessKill, Params: map[string]string{"mode": "crash"}})
	if e != nil || !inj.Applied || dbRunning {
		t.Fatal(inj, e)
	}
	status, e := b.ServiceStatus(context.Background(), "db")
	if e != nil || !strings.Contains(status, `"running":false`) {
		t.Fatal(status, e)
	}
	if _, e = b.RestartService(context.Background(), "db"); e != nil || !dbRunning {
		t.Fatal(e)
	}
	if _, e = b.ServiceStatus(context.Background(), "outside"); e == nil {
		t.Fatal("unknown service observed")
	}
	if _, e = b.RestartService(context.Background(), "outside"); e == nil {
		t.Fatal("unknown service mutated")
	}
	for _, line := range events {
		if strings.Contains(line, "-api") || strings.HasPrefix(line, "volume ") || strings.HasPrefix(line, "rm ") {
			t.Fatal("unrelated mutation", line)
		}
	}
}

func TestGraphLogsOnlyDeclaredBackend(t *testing.T) {
	b := &Backend{services: map[string]*dockerbackend.Backend{}}
	if _, e := b.ServiceLogs(context.Background(), "outside"); e == nil {
		t.Fatal("outside graph")
	}
	// A backend not set up must fail, never select a container from caller text.
	b.services["db"] = &dockerbackend.Backend{}
	if _, e := b.ServiceLogs(context.Background(), "db"); e == nil {
		t.Fatal("before setup")
	}
}

// macOS /var temporary paths and an explicit symlinked project root must use
// the same canonical base for containment. Child symlink escapes still fail.
func TestPrepareCanonicalProjectRootAndEscapingBuild(t *testing.T) {
	root := t.TempDir()
	if e := os.Mkdir(filepath.Join(root, "app"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "app", "Dockerfile"), []byte("FROM scratch\n"), 0600); e != nil {
		t.Fatal(e)
	}
	text := "services:\n  api:\n    build: {context: ./app}\n    expose: [8080]\n    x-korix-readiness: /health\n"
	if e := os.WriteFile(filepath.Join(root, "compose.yaml"), []byte(text), 0600); e != nil {
		t.Fatal(e)
	}
	alias := filepath.Join(t.TempDir(), "project")
	if e := os.Symlink(root, alias); e != nil {
		t.Fatal(e)
	}
	p := pol()
	p.TrustedLocalBuild = true
	a, e := Prepare(root, "compose.yaml", p)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Prepare(alias, "compose.yaml", p)
	if e != nil || a.Application.Fingerprint != b.Application.Fingerprint {
		t.Fatal("canonical root rejected", e)
	}
	if e := os.RemoveAll(filepath.Join(root, "app")); e != nil {
		t.Fatal(e)
	}
	outside := t.TempDir()
	if e := os.WriteFile(filepath.Join(outside, "Dockerfile"), []byte("FROM scratch\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, filepath.Join(root, "app")); e != nil {
		t.Fatal(e)
	}
	if _, e := Prepare(alias, "compose.yaml", p); e == nil {
		t.Fatal("external build-context symlink admitted")
	}
}
