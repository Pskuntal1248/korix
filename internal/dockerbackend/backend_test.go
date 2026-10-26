package dockerbackend

import (
	"context"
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
	calls   []string
	running bool
	addr    string
	left    string // what `ps -aq` lists
	failOn  string // substring of a call that errors
}

func (f *fake) exec(_ context.Context, args ...string) (string, error) {
	c := strings.Join(args, " ")
	f.calls = append(f.calls, c)
	if f.failOn != "" && strings.Contains(c, f.failOn) {
		return "", errFake
	}
	switch {
	case args[0] == "port":
		return f.addr + "\n", nil
	case args[0] == "inspect":
		if f.running {
			return `[{"State":{"Running":true,"Status":"running"}}]`, nil
		}
		return `[{"State":{"Running":false,"Status":"exited","ExitCode":137}}]`, nil
	case args[0] == "exec" && len(args) > 3 && args[3] == "1":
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
	for _, want := range []string{"korix.run=" + rid, "127.0.0.1::8080", "--read-only"} {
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

func TestProcessKillConfirmedByInspect(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if err := b.Setup(context.Background(), scn("img")); err != nil {
		t.Fatal(err)
	}
	inj, err := b.Inject(context.Background(), scenario.Fault{ID: "k", Type: scenario.FaultProcessKill})
	if err != nil || !inj.Applied || !strings.Contains(inj.Evidence, "exited") {
		t.Fatalf("inj=%+v err=%v", inj, err)
	}
}

func TestKillNotConfirmedWhenStillRunning(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	_ = b.Setup(context.Background(), scn("img"))
	f.failOn = "exec korix-app" // the kill command "fails" and the container stays up
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	inj, err := b.Inject(ctx, scenario.Fault{ID: "k", Type: scenario.FaultProcessKill})
	if inj.Applied {
		t.Fatalf("must not claim applied: %+v err=%v", inj, err)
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
