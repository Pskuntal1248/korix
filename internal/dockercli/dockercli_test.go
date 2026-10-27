package dockercli

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const rid = "run-12345678"

func TestRunArgs(t *testing.T) {
	a, err := RunArgs(RunSpec{
		Name: "app", Image: "img:1", Labels: Labels(rid, "app"), Network: "n1",
		Publish: "127.0.0.1::8080", MemoryMB: 64, CPUs: "0.5", ReadOnly: true,
		Env: map[string]string{"B": "2", "A": "1"}, Command: []string{"serve"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"run", "-d", "--name", "app",
		"--label", "korix.managed=true", "--label", "korix.role=app", "--label", "korix.run=" + rid,
		"--network", "n1", "-p", "127.0.0.1::8080", "--memory", "64m", "--cpus", "0.5", "--read-only",
		"-e", "A=1", "-e", "B=2", "img:1", "serve"}
	if !reflect.DeepEqual(a, want) {
		t.Fatalf("got  %v\nwant %v", a, want)
	}
	for _, bad := range []string{"--privileged", "host", "-v"} {
		for _, x := range a {
			if x == bad {
				t.Fatalf("unsafe flag %q present", bad)
			}
		}
	}
}

func TestRunArgsRejects(t *testing.T) {
	ok := RunSpec{Name: "a", Image: "i", Labels: Labels(rid, "app")}
	cases := map[string]func(*RunSpec){
		"no name":      func(s *RunSpec) { s.Name = "" },
		"no image":     func(s *RunSpec) { s.Image = "" },
		"no run label": func(s *RunSpec) { s.Labels = map[string]string{} },
		"short run id": func(s *RunSpec) { s.Labels = Labels("x", "app") },
		"flag image":   func(s *RunSpec) { s.Image = "--privileged" },
	}
	for n, m := range cases {
		t.Run(n, func(t *testing.T) {
			s := ok
			m(&s)
			if _, err := RunArgs(s); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestValidRunID(t *testing.T) {
	for id, want := range map[string]bool{"": false, "short": false, "run-12345678": true, "UPPER-12345678": false, "a b-12345678": false, "-run-12345678": false} {
		if ValidRunID(id) != want {
			t.Errorf("ValidRunID(%q) != %v", id, want)
		}
	}
}

func TestParseInspectState(t *testing.T) {
	// Synthetic, shaped like Docker's documented `docker inspect` output.
	s, err := ParseInspectState(`[{"Id":"abc","State":{"Status":"exited","Running":false,"ExitCode":137}}]`)
	if err != nil || s.Running || s.ExitCode != 137 || s.Status != "exited" {
		t.Fatalf("%+v %v", s, err)
	}
	for _, bad := range []string{``, `{}`, `[]`, `[{},{}]`, `not json`} {
		if _, err := ParseInspectState(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestParsePort(t *testing.T) {
	if p, err := ParsePort("127.0.0.1:49153\n"); err != nil || p != "127.0.0.1:49153" {
		t.Fatalf("%q %v", p, err)
	}
	if _, err := ParsePort("0.0.0.0:49153\n"); err == nil {
		t.Fatal("a non-loopback mapping must be rejected")
	}
	if _, err := ParsePort(""); err == nil {
		t.Fatal("empty must error")
	}
}

func fakeExec(calls *[]string, responses map[string]string, failOn string) Exec {
	return func(_ context.Context, args ...string) (string, error) {
		k := strings.Join(args, " ")
		*calls = append(*calls, k)
		if failOn != "" && strings.Contains(k, failOn) {
			return "", errors.New("boom")
		}
		for p, out := range responses {
			if strings.HasPrefix(k, p) {
				return out, nil
			}
		}
		return "", nil
	}
}

func TestCleanupIsScopedToRunLabel(t *testing.T) {
	var calls []string
	x := fakeExec(&calls, map[string]string{"ps -aq": "c1\nc2\n", "network ls": "n1\n", "image ls": "i1\n"}, "")
	removed, err := Cleanup(context.Background(), x, rid)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 4 {
		t.Fatalf("removed %v", removed)
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "ps ") || strings.HasPrefix(c, "network ls") || strings.HasPrefix(c, "image ls") {
			if !strings.Contains(c, "label=korix.run="+rid) {
				t.Fatalf("listing not scoped to the run label: %q", c)
			}
		}
		if strings.Contains(c, "prune") || strings.Contains(c, "rm -f $(") {
			t.Fatalf("broad cleanup command: %q", c)
		}
	}
}

func TestCleanupRefusesBadRunID(t *testing.T) {
	var calls []string
	for _, id := range []string{"", "x", "label=korix.run"} {
		if _, err := Cleanup(context.Background(), fakeExec(&calls, nil, ""), id); err == nil {
			t.Fatalf("expected refusal for %q", id)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("docker must not be called for an invalid id: %v", calls)
	}
}

func TestCleanupReportsPartialFailure(t *testing.T) {
	var calls []string
	x := fakeExec(&calls, map[string]string{"ps -aq": "c1\n", "network ls": "n1\n"}, "rm -f c1")
	removed, err := Cleanup(context.Background(), x, rid)
	if err == nil || !strings.Contains(err.Error(), "c1") {
		t.Fatalf("failure must be reported: %v", err)
	}
	if len(removed) != 1 || removed[0] != "network n1" {
		t.Fatalf("later steps must still run: %v", removed)
	}
}

func TestLeftovers(t *testing.T) {
	var calls []string
	left, err := Leftovers(context.Background(), fakeExec(&calls, map[string]string{"ps -aq": "c9\n"}, ""), rid)
	if err != nil || len(left) != 1 || left[0] != "container c9" {
		t.Fatalf("%v %v", left, err)
	}
	if _, err := Leftovers(context.Background(), fakeExec(&calls, nil, ""), ""); err == nil {
		t.Fatal("invalid id must error")
	}
}

func TestBuildAndNetworkArgs(t *testing.T) {
	b, err := BuildArgs(rid, "korix-smoke:"+rid, "ctx")
	if err != nil || b[0] != "build" || !strings.Contains(strings.Join(b, " "), "korix.run="+rid) {
		t.Fatalf("%v %v", b, err)
	}
	if _, err := BuildArgs("x", "t", "c"); err == nil {
		t.Fatal("bad id must error")
	}
	n, err := NetworkCreateArgs(rid, "net-"+rid)
	if err != nil || n[0] != "network" || n[len(n)-1] != "net-"+rid {
		t.Fatalf("%v %v", n, err)
	}
}

func TestParseStopSignal(t *testing.T) {
	if sig, set, err := ParseStopSignal(`[{"Config":{"StopSignal":"SIGQUIT"}}]`); err != nil || sig != "SIGQUIT" || !set {
		t.Fatalf("%q %v %v", sig, set, err)
	}
	if sig, set, err := ParseStopSignal(`[{"Config":{}}]`); err != nil || sig != "SIGTERM" || set {
		t.Fatalf("none configured means docker's SIGTERM: %q %v %v", sig, set, err)
	}
	if _, _, err := ParseStopSignal(`[]`); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseEnvAndWithEnv(t *testing.T) {
	m, err := ParseEnv(`[{"Config":{"Env":["PATH=/bin","A=b=c","EMPTY"]}}]`)
	if err != nil || m["PATH"] != "/bin" || m["A"] != "b=c" || m["EMPTY"] != "" || len(m) != 3 {
		t.Fatalf("m=%v err=%v", m, err)
	}
	if _, err := ParseEnv(`[]`); err == nil {
		t.Fatal("want error for no result")
	}
	base := RunSpec{Env: map[string]string{"A": "1"}}
	got := WithEnv(base, "A", "2")
	if got.Env["A"] != "2" || base.Env["A"] != "1" {
		t.Fatalf("base must not change: base=%v got=%v", base.Env, got.Env)
	}
	if WithEnv(RunSpec{}, "K", "v").Env["K"] != "v" {
		t.Fatal("nil base env")
	}
}

func TestEnvEqualsIsExact(t *testing.T) {
	out := `[{"Config":{"Env":["A=b=c","E="]}}]`
	for _, c := range []struct {
		k, v string
		want bool
	}{{"A", "b=c", true}, {"A", "b", false}, {"A", "b=c ", false}, {"E", "", true}, {"MISSING", "", false}} {
		got, err := EnvEquals(out, c.k, c.v)
		if err != nil || got != c.want {
			t.Errorf("%s=%q got %v err %v", c.k, c.v, got, err)
		}
	}
}

func TestRunArgsTmpfs(t *testing.T) {
	a, err := RunArgs(RunSpec{Name: "a", Image: "i", Labels: Labels(rid, "app"), ReadOnly: true, Tmpfs: []string{"/var/cache/nginx"}})
	if err != nil {
		t.Fatal(err)
	}
	j := strings.Join(a, " ")
	if !strings.Contains(j, "--tmpfs /var/cache/nginx:rw,nosuid,nodev,noexec,size=64m") {
		t.Fatalf("got %s", j)
	}
	for _, bad := range []string{"", "rel", "/", "/a:rw,exec", "/a b", "/a,b"} {
		if _, err := RunArgs(RunSpec{Name: "a", Image: "i", Labels: Labels(rid, "app"), Tmpfs: []string{bad}}); err == nil {
			t.Errorf("tmpfs %q must be rejected", bad)
		}
	}
}

func TestRunOwnedVolumesAndBudgetFlags(t *testing.T) {
	s := RunSpec{Name: "test", Image: "test", Labels: Labels(rid, "app"), PIDs: 90, CPUs: "0.5", TmpfsMiB: 32, Tmpfs: []string{"/tmp"}, Volumes: []VolumeMount{{Name: "korix-" + rid + "-data", Target: "/data"}}}
	args, e := RunArgs(s)
	if e != nil {
		t.Fatal(e)
	}
	text := strings.Join(args, " ")
	for _, want := range []string{"--pids-limit 90", "--cpus 0.5", "size=32m", "--mount type=volume,src=korix-" + rid + "-data,dst=/data"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	s.Volumes[0].Name = "other-data"
	if _, e = RunArgs(s); e == nil {
		t.Fatal("cross-run mount accepted")
	}
}
func TestCleanupIncludesRunOwnedVolumes(t *testing.T) {
	var calls []string
	x := fakeExec(&calls, map[string]string{"volume ls": "v1\n"}, "")
	removed, e := Cleanup(context.Background(), x, rid)
	if e != nil || len(removed) != 1 || removed[0] != "volume v1" {
		t.Fatal(removed, e)
	}
	left, e := Leftovers(context.Background(), x, rid)
	if e != nil || len(left) != 1 || left[0] != "volume v1" {
		t.Fatal(left, e)
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "volume ls") && !strings.Contains(c, "label=korix.run="+rid) {
			t.Fatal(c)
		}
	}
}
