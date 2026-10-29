package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/onboarding"
)

// The fixture's declared writable path must travel inference -> compiled
// scenario -> docker run args as a bounded tmpfs mount, and the app root
// must stay read-only. A read-only root with no /tmp mount is the startup
// defect this guards: the app seeds its sqlite database under /tmp.
func TestWritablePathsReachDockerRunArgsWithReadOnlyRoot(t *testing.T) {
	const root = "../../test/flaskr-model"
	prof, e := onboarding.Load(root + "/profile.yaml")
	if e != nil {
		t.Fatal(e)
	}
	sc, e := onboarding.Compile(prof, root, "")
	if e != nil {
		t.Fatal(e)
	}
	if got := sc.Scenario.App.WritablePaths; len(got) != 1 || got[0] != "/tmp" {
		t.Fatalf("compiled scenario must carry the declared writable path, got %+v", got)
	}
	// Source materialization is wired by the runner (covered elsewhere); the
	// contract under test is writable path -> docker run args.
	sc.Scenario.App.Source = nil
	var calls []string
	b := dockerbackend.NewOS("run-test-writable", root)
	b.Exec = func(_ context.Context, args ...string) (string, error) {
		c := strings.Join(args, " ")
		calls = append(calls, c)
		switch {
		case len(args) > 2 && args[0] == "image" && args[1] == "inspect":
			return "sha256:" + strings.Repeat("a", 64), nil
		case len(args) > 3 && args[0] == "container" && args[1] == "inspect":
			if args[3] == "{{.Image}}" {
				return "sha256:" + strings.Repeat("a", 64), nil
			}
			return `{"image":"sha256:` + strings.Repeat("a", 64) + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"testnet","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{"/tmp":"rw,nosuid,nodev,noexec,size=64m"}}`, nil
		case args[0] == "inspect":
			return `[{"State":{"Running":true,"Status":"running","ExitCode":0}}]`, nil
		case args[0] == "port":
			return "127.0.0.1:49153\n", nil
		}
		return "", nil
	}
	if err := b.Setup(context.Background(), sc.Scenario); err != nil {
		t.Fatal(err)
	}
	run := ""
	for _, c := range calls {
		if strings.HasPrefix(c, "run ") {
			run = c
		}
	}
	if run == "" {
		t.Fatalf("no docker run call in:\n%s", strings.Join(calls, "\n"))
	}
	if !strings.Contains(run, "--read-only") {
		t.Fatalf("app root must stay read-only: %s", run)
	}
	want := "--tmpfs /tmp:rw,nosuid,nodev,noexec,size=64m"
	if !strings.Contains(run, want) {
		t.Fatalf("declared path must become a bounded tmpfs, want %q in: %s", want, run)
	}
}
