package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/runner"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDurableResultPrivateReplaceAndRefusedDestination(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, "result.json")
	outside := filepath.Join(t.TempDir(), "untouched")
	if e := os.WriteFile(outside, []byte("private-existing"), 0644); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, path); e != nil {
		t.Fatal(e)
	}
	body := []byte(`{"passed":false,"scored":false,"reason":"interrupted"}`)
	if e := durableEvidence(path, body); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(outside)
	if e != nil || string(b) != "private-existing" {
		t.Fatal("followed symlink", e)
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 {
		t.Fatal(st, e)
	}
	b, e = os.ReadFile(path)
	if e != nil || string(b) != string(body) {
		t.Fatal(string(b), e)
	}
	blocked := filepath.Join(d, "blocked")
	if e = os.Mkdir(blocked, 0700); e != nil {
		t.Fatal(e)
	}
	if e = durableEvidence(blocked, body); e == nil {
		t.Fatal("directory replaced")
	}
	left, e := filepath.Glob(filepath.Join(d, ".evidence-*"))
	if e != nil || len(left) != 0 {
		t.Fatal(left, e)
	}
}
func TestKilledTerminalWriterHelper(t *testing.T) {
	d := os.Getenv("KORIX_TEST_RESULT_WRITER")
	if d == "" {
		return
	}
	for i := 0; ; i++ {
		b, _ := json.Marshal(map[string]any{"sequence": i, "payload": strings.Repeat("x", 1<<20)})
		if durableEvidence(filepath.Join(d, "result.json"), b) != nil {
			os.Exit(4)
		}
		if i == 3 {
			if os.WriteFile(filepath.Join(d, "ready"), nil, 0600) != nil {
				os.Exit(5)
			}
		}
	}
}
func TestKilledWriterLeavesCompletePrivateTerminalArtifact(t *testing.T) {
	d := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilledTerminalWriterHelper$")
	cmd.Env = append(os.Environ(), "KORIX_TEST_RESULT_WRITER="+d)
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e := os.Stat(filepath.Join(d, "ready")); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("writer not ready")
		}
		time.Sleep(time.Millisecond)
	}
	if e := cmd.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	_ = cmd.Wait()
	path := filepath.Join(d, "result.json")
	b, e := os.ReadFile(path)
	if e != nil || !json.Valid(b) {
		t.Fatal("torn result after process death", e)
	}
	var v struct {
		Sequence int
		Payload  string
	}
	if e = json.Unmarshal(b, &v); e != nil || v.Sequence < 3 || len(v.Payload) != 1<<20 {
		t.Fatal("incomplete terminal artifact", e)
	}
	st, e := os.Stat(path)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, e)
	}
	code, view, se := do("inspect-run", "--out", d)
	if code != 0 || !strings.Contains(view, `"result.json"`) {
		t.Fatal(code, se)
	}
}
func TestCLIResultHasPrivateModeInPermissiveOutput(t *testing.T) {
	f := &fakeBackend{}
	useFake(t, f)
	p, out := writeScenario(t)
	if e := os.Mkdir(out, 0755); e != nil {
		t.Fatal(e)
	}
	if code, _, se := do("run", "--out", out, p); code != 0 {
		t.Fatal(code, se)
	}
	st, e := os.Stat(filepath.Join(out, "result.json"))
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("terminal result not private", st, e)
	}
}

type terminalFailureBackend struct {
	*fakeBackend
	dir string
}

func (f *terminalFailureBackend) Teardown(c context.Context) error {
	if e := f.fakeBackend.Teardown(c); e != nil {
		return e
	}
	return os.Mkdir(filepath.Join(f.dir, "result.json"), 0700)
}
func TestTerminalPublicationFailureNeverPrintsPass(t *testing.T) {
	f := &fakeBackend{}
	useFake(t, f)
	p, out := writeScenario(t)
	newBackend = func(string, string) runner.Backend { return &terminalFailureBackend{f, out} }
	code, stdout, se := do("run", "--out", out, p)
	if code != 3 || strings.Contains(stdout, "PASSED") || !f.tornDown.Load() || !strings.Contains(se, "error:") {
		t.Fatal(code, stdout, se)
	}
	if _, e := os.Stat(filepath.Join(out, "ledger.jsonl")); e != nil {
		t.Fatal("lost phase evidence", e)
	}
}
