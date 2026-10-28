package dockerbackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// These tests use a FAKE docker (synthetic output in Docker's documented
// formats) and a local httptest server standing in for the app. They prove
// Korix's own logic, not Docker's behavior.

const rid = "unit-test-run-0001"

type fake struct {
	calls      []string
	running    bool
	addr       string
	left       string          // what `ps -aq` lists
	failOn     string          // substring of a call that errors
	honors     map[string]bool // signals the fake app dies on, e.g. KILL
	stopSig    string          // Config.StopSignal the fake image reports ("" = none)
	stopFails  bool            // docker stop leaves the container running
	env        []string        // Config.Env of the last `run`
	logs       string          // output of `docker logs`
	portDies   bool            // `port` fails and the container is stopped afterwards (exited mid-lookup)
	portFails  bool            // `port` fails while the container keeps running
	exitsOnRun bool            // a recreated container starts and exits at once
	addrs      []string        // successive published addresses for `port`
}

func (f *fake) exec(_ context.Context, args ...string) (string, error) {
	c := strings.Join(args, " ")
	f.calls = append(f.calls, c)
	if f.failOn != "" && strings.Contains(c, f.failOn) {
		return "", errFake
	}
	switch {
	case len(args) > 1 && (args[0] == "container" || args[0] == "image") && args[1] == "inspect":
		if args[3] == RunningStateFormat {
			return fmt.Sprintf(`{"running":%t}`, f.running), nil
		}
		if args[3] == dockercli.InvariantFormat {
			return `{"image":"sha256:` + strings.Repeat("a", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
		}
		return "sha256:" + strings.Repeat("a", 64), nil
	case args[0] == "port" && (f.portDies || f.portFails):
		if f.portDies {
			f.running = false
		}
		return "", errFake
	case args[0] == "port":
		if len(f.addrs) > 0 {
			f.addr, f.addrs = f.addrs[0], f.addrs[1:]
		}
		return f.addr + "\n", nil
	case args[0] == "logs":
		return f.logs, nil
	case args[0] == "rm":
		f.running = false
	case args[0] == "run":
		f.env = nil
		for i, a := range args {
			if a == "-e" && i+1 < len(args) {
				f.env = append(f.env, args[i+1])
			}
		}
		f.running = !f.exitsOnRun
	case args[0] == "inspect":
		envJSON, _ := json.Marshal(f.env)
		cfg := `"Config":{"StopSignal":"` + f.stopSig + `","Env":` + string(envJSON) + `}`
		if f.running {
			return `[{` + cfg + `,"State":{"Running":true,"Status":"running"}}]`, nil
		}
		return `[{` + cfg + `,"State":{"Running":false,"Status":"exited","ExitCode":143}}]`, nil
	case args[0] == "stop":
		if !f.stopFails {
			f.running = false
		}
	case args[0] == "kill" && len(args) >= 4 && f.honors[args[2]]:
		f.running = false
	case args[0] == "ps":
		return f.left, nil
	}
	return "", nil
}

type fakeErr struct{}

func (fakeErr) Error() string { return "fake failure" }

var errFake = fakeErr{}

func scn(image string) *scenario.Scenario {
	return &scenario.Scenario{App: scenario.App{Image: image, Port: 8080,
		Health: scenario.Health{Path: "/", Within: scenario.Duration{Duration: 2 * time.Second}}}}
}

func setup(t *testing.T, f *fake) (*Backend, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	t.Cleanup(srv.Close)
	f.addr = strings.TrimPrefix(srv.URL, "http://")
	f.running = true
	b := &Backend{RunID: rid, Exec: f.exec, Poll: 10 * time.Millisecond}
	return b, srv
}

func TestSetupIsLabeledLoopbackAndHealthy(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if err := b.Setup(context.Background(), scn("busybox:1.36")); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(f.calls, "\n")
	for _, want := range []string{"korix.run=" + rid, "127.0.0.1::8080"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in calls:\n%s", want, all)
		}
	}
	for _, bad := range []string{"--privileged", "--network host", " -v ", "prune"} {
		if strings.Contains(all, bad) {
			t.Errorf("unsafe %q in calls", bad)
		}
	}
	if err := b.WaitHealthy(context.Background(), scn("x")); err != nil {
		t.Fatal(err)
	}
}

func killFault(mode string) scenario.Fault {
	p := map[string]string{}
	if mode != "" {
		p["mode"] = mode
	}
	return scenario.Fault{ID: "k", Type: scenario.FaultProcessKill, Params: p}
}

func started(t *testing.T, f *fake) *Backend {
	t.Helper()
	b, _ := setup(t, f)
	b.ConfirmWait = 150 * time.Millisecond
	if err := b.Setup(context.Background(), scn("img")); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	return b
}

func TestCrashModeUsesHostSideKillAndIsConfirmedByInspect(t *testing.T) {
	f := &fake{honors: map[string]bool{"KILL": true}}
	b := started(t, f)
	inj, err := b.Inject(context.Background(), killFault("crash"))
	if err != nil || !inj.Applied || !strings.Contains(inj.Evidence, "signal=SIGKILL") || !strings.Contains(inj.Evidence, "exited") {
		t.Fatalf("inj=%+v err=%v", inj, err)
	}
	if f.calls[0] != "kill --signal KILL korix-app-"+rid {
		t.Fatalf("must signal from the host, not exec into the container: %v", f.calls)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "exec ") {
			t.Fatalf("injection must not depend on tools inside the image: %v", f.calls)
		}
	}
}

func TestGracefulUsesDockerStopWithTimeoutAndRecordsEffectiveSignal(t *testing.T) {
	cases := []struct {
		name, stopSig, wantSig, wantSrc string
	}{
		{"image sets none", "", "SIGTERM", "docker default"},
		{"image sets SIGQUIT", "SIGQUIT", "SIGQUIT", "configured by the image"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fake{stopSig: c.stopSig}
			b := started(t, f)
			fault := killFault("graceful")
			fault.Params["grace"] = "7s"
			inj, err := b.Inject(context.Background(), fault)
			if err != nil || !inj.Applied {
				t.Fatalf("inj=%+v err=%v", inj, err)
			}
			for _, w := range []string{"stop_signal=" + c.wantSig, c.wantSrc, "grace=7s", "elapsed=", "exit=143", "not determined"} {
				if !strings.Contains(inj.Evidence, w) {
					t.Errorf("evidence missing %q: %s", w, inj.Evidence)
				}
			}
			if strings.Contains(strings.ToLower(inj.Evidence), "escalat") && !strings.Contains(inj.Evidence, "not determined") {
				t.Errorf("must not claim escalation: %s", inj.Evidence)
			}
			stop := ""
			for _, call := range f.calls {
				if strings.HasPrefix(call, "stop") {
					stop = call
				}
			}
			if stop != "stop --time 7 korix-app-"+rid {
				t.Fatalf("stop call = %q (must not override the image's stop signal)", stop)
			}
		})
	}
}

func TestGracefulStopThatLeavesContainerRunningIsNotApplied(t *testing.T) {
	f := &fake{stopFails: true}
	b := started(t, f)
	inj, err := b.Inject(context.Background(), killFault("graceful"))
	if err != nil || inj.Applied || !strings.Contains(inj.Evidence, "still running") {
		t.Fatalf("inj=%+v err=%v", inj, err)
	}
}

func TestModeDefaultsToCrashAndIsRecordedAsDefault(t *testing.T) {
	f := &fake{honors: map[string]bool{"KILL": true}}
	b := started(t, f)
	inj, err := b.Inject(context.Background(), killFault(""))
	if err != nil || !inj.Applied || !strings.Contains(inj.Evidence, "mode=crash (default)") {
		t.Fatalf("inj=%+v err=%v", inj, err)
	}
	if f.calls[0] != "kill --signal KILL korix-app-"+rid {
		t.Fatalf("calls=%v", f.calls)
	}
}

func TestUnknownModeIsRefusedWithNoDockerCall(t *testing.T) {
	f := &fake{honors: map[string]bool{"KILL": true}}
	b := started(t, f)
	for _, m := range []string{"term", "kill9"} {
		if _, err := b.Inject(context.Background(), killFault(m)); err == nil {
			t.Errorf("mode %q must be refused", m)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("no docker call may happen for an invalid mode: %v", f.calls)
	}
}

func TestUnimplementedFaultAndComposeRefused(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	_ = b.Setup(context.Background(), scn("img"))
	if _, err := b.Inject(context.Background(), scenario.Fault{ID: "n", Type: scenario.FaultNetworkBlock}); err == nil {
		t.Error("network_block must be refused, not approximated")
	}
	s := scn("")
	s.App.Compose = &scenario.Compose{File: "c.yml", Service: "a", Port: 1}
	if err := (&Backend{RunID: rid, Exec: f.exec}).Setup(context.Background(), s); err == nil {
		t.Error("compose must be refused")
	}
}

func TestTeardownReportsLeftoversAndRefusesBadID(t *testing.T) {
	f := &fake{left: "abc\n"} // stays listed after cleanup: removal "did not work"
	b := &Backend{RunID: rid, Exec: f.exec}
	err := b.Teardown(context.Background())
	if err == nil || !strings.Contains(err.Error(), "left container abc") {
		t.Fatalf("expected leftover report, got %v", err)
	}
	f2 := &fake{}
	if err := (&Backend{RunID: "x", Exec: f2.exec}).Teardown(context.Background()); err == nil || len(f2.calls) != 0 {
		t.Errorf("bad run id must not run any docker command; calls=%v err=%v", f2.calls, err)
	}
}

func TestTeardownSafeAfterPartialSetup(t *testing.T) {
	f := &fake{failOn: "run -d"}
	b, _ := setup(t, f)
	if err := b.Setup(context.Background(), scn("img")); err == nil {
		t.Fatal("setup should fail")
	}
	f.failOn = ""
	if err := b.Teardown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestExecCheckSeparatesInfraFromCommandExit(t *testing.T) {
	cases := map[string]struct {
		err      error
		wantCode int
		wantErr  bool
	}{
		"ok":                {nil, 0, false},
		"command exit 3":    {&dockercli.ExitError{Code: 3, Stderr: "no"}, 3, false},
		"docker error 125":  {&dockercli.ExitError{Code: 125, Stderr: "daemon"}, 0, true},
		"docker not found":  {errors.New("exec: docker: not found"), 0, true},
		"wrapped exit code": {fmt.Errorf("wrap: %w", &dockercli.ExitError{Code: 7}), 7, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fake{}
			b, _ := setup(t, f)
			if err := b.Setup(context.Background(), scn("img")); err != nil {
				t.Fatal(err)
			}
			b.Exec = func(_ context.Context, args ...string) (string, error) { return "", c.err }
			code, _, err := b.CheckEnv().Exec(context.Background(), "x")
			if (err != nil) != c.wantErr || code != c.wantCode {
				t.Fatalf("code=%d err=%v", code, err)
			}
		})
	}
}

func TestUnsupportedAppDataIsRefusedNotIgnored(t *testing.T) {
	s := scn("img")
	s.App.Data = &scenario.Data{Schema: "s.sql"}
	f := &fake{}
	if err := (&Backend{RunID: rid, Exec: f.exec}).Setup(context.Background(), s); err == nil || len(f.calls) != 0 {
		t.Fatalf("data must be refused before any docker call; err=%v calls=%v", err, f.calls)
	}
}

func TestMemoryDefaultIsExplicit(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	b.MemoryMB = 128
	_ = b.Setup(context.Background(), scn("img"))
	if !strings.Contains(strings.Join(f.calls, "\n"), "--memory 128m") {
		t.Fatal("configured memory not used")
	}
}

func TestExecIntoStoppedContainerIsAppStateButRunningOrUnreachableIsInfra(t *testing.T) {
	daemonErr := &dockercli.ExitError{Code: 1, Stderr: "Error response from daemon: container abc is not running"}
	cases := []struct {
		name     string
		inspect  string // inspect output; "" means inspect fails
		wantCode int
		wantErr  bool
	}{
		{"stopped container", `[{"State":{"Running":false,"Status":"exited","ExitCode":137}}]`, 1, false},
		{"running container: docker refused for another reason", `[{"State":{"Running":true,"Status":"running"}}]`, 0, true},
		{"cannot inspect: docker unreachable", "", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fake{}
			b, _ := setup(t, f)
			if err := b.Setup(context.Background(), scn("img")); err != nil {
				t.Fatal(err)
			}
			b.Exec = func(_ context.Context, args ...string) (string, error) {
				if args[0] == "inspect" {
					if c.inspect == "" {
						return "", errors.New("cannot connect")
					}
					return c.inspect, nil
				}
				return "", daemonErr
			}
			code, _, err := b.CheckEnv().Exec(context.Background(), "x")
			if (err != nil) != c.wantErr || code != c.wantCode {
				t.Fatalf("code=%d err=%v", code, err)
			}
		})
	}
}

func TestIsDaemonError(t *testing.T) {
	if !dockercli.IsDaemonError(&dockercli.ExitError{Code: 1, Stderr: "Cannot connect to the Docker daemon at unix:///x"}) {
		t.Error("no daemon")
	}
	if dockercli.IsDaemonError(&dockercli.ExitError{Code: 3, Stderr: "my app failed"}) || dockercli.IsDaemonError(errors.New("x")) {
		t.Error("an ordinary command failure is not a daemon error")
	}
}

func TestRootIsReadOnlyWithOnlyDeclaredTmpfs(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	sc := scn("img")
	sc.App.WritablePaths = []string{"/var/cache/nginx", "/var/run"}
	if err := b.Setup(context.Background(), sc); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(f.calls, "\n")
	for _, want := range []string{"--read-only", "--tmpfs /var/cache/nginx:rw,nosuid,nodev,noexec,size=64m", "--tmpfs /var/run:rw,nosuid,nodev,noexec,size=64m"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	if strings.Count(all, "--tmpfs") != 2 {
		t.Errorf("only declared paths may be mounted, got:\n%s", all)
	}
}

func TestNoDeclaredPathsMeansNoTmpfs(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if err := b.Setup(context.Background(), scn("img")); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(f.calls, "\n")
	if !strings.Contains(all, "--read-only") || strings.Contains(all, "--tmpfs") {
		t.Fatalf("want read-only and no default tmpfs:\n%s", all)
	}
}

func TestWritableRootIsExplicitOptIn(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	b.WritableRoot = true
	if err := b.Setup(context.Background(), scn("img")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(f.calls, "\n"), "--read-only") {
		t.Fatal("WritableRoot must not pass --read-only")
	}
}

func TestRedactLogMasksCommonShapesBestEffort(t *testing.T) {
	in := "DB_PASSWORD=hunter2 api_key: abc123 Authorization: Bearer abcdefgh12345 url postgres://u:pw@h/db plain line"
	out := redactLog(in)
	for _, leak := range []string{"hunter2", "abc123", "abcdefgh12345", ":pw@"} {
		if strings.Contains(out, leak) {
			t.Errorf("leaked %q: %s", leak, out)
		}
	}
	if !strings.Contains(out, "plain line") {
		t.Errorf("over-redacted: %s", out)
	}
}

func TestSetupExplainsAnAppThatExitsAtStart(t *testing.T) {
	f := &fake{portDies: true, logs: "nginx: [emerg] mkdir() \"/var/cache/nginx/client_temp\" failed (30: Read-only file system)"}
	b, _ := setup(t, f)
	err := b.Setup(context.Background(), scn("img"))
	if err == nil {
		t.Fatal("setup must fail")
	}
	for _, want := range []string{"exited right after start", "exit code 143", "Read-only file system"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestSetupKeepsOriginalPortErrorWhenAppIsRunning(t *testing.T) {
	f := &fake{portFails: true}
	b, _ := setup(t, f)
	err := b.Setup(context.Background(), scn("img"))
	if err == nil || strings.Contains(err.Error(), "exited right after start") || !strings.Contains(err.Error(), "port:") {
		t.Fatalf("%v", err)
	}
}
