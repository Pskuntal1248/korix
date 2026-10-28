package sourceprep

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPreparedSourceKilledWriterDoesNotBlockConfirmedRetry(t *testing.T) {
	if os.Getenv("KORIX_PREP_CRASH_CHILD") == "yes" {
		specRaw, _ := os.ReadFile(os.Getenv("KORIX_PREP_SPEC"))
		var s Spec
		if json.Unmarshal(specRaw, &s) != nil {
			os.Exit(11)
		}
		project := os.Getenv("KORIX_PREP_PROJECT")
		p, e := Prepare(context.Background(), project, s)
		if e != nil {
			os.Exit(12)
		}
		_ = materialize(context.Background(), project, os.Getenv("KORIX_PREP_DEST"), p, func(stage string) error {
			if stage == "copied" {
				os.WriteFile(os.Getenv("KORIX_PREP_READY"), []byte("ready"), 0600)
				select {}
			}
			return nil
		})
		os.Exit(13)
	}
	project, s := source(t)
	p, e := Prepare(context.Background(), project, s)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	destination := filepath.Join(dir, p.Digest)
	ready := filepath.Join(dir, "ready")
	spec := filepath.Join(dir, "spec.json")
	raw, _ := json.Marshal(s)
	os.WriteFile(spec, raw, 0600)
	cmd := exec.Command(os.Args[0], "-test.run=^TestPreparedSourceKilledWriterDoesNotBlockConfirmedRetry$")
	cmd.Env = append(os.Environ(), "KORIX_PREP_CRASH_CHILD=yes", "KORIX_PREP_PROJECT="+project, "KORIX_PREP_DEST="+destination, "KORIX_PREP_READY="+ready, "KORIX_PREP_SPEC="+spec)
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e := os.Stat(ready); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("copy child not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cmd.Process.Kill()
	cmd.Wait()
	if _, e = os.Stat(destination); !os.IsNotExist(e) {
		t.Fatal("partial digest snapshot published")
	}
	entries, _ := os.ReadDir(dir)
	staging := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".prepared-source-stage-") {
			staging++
		}
	}
	if staging != 1 {
		t.Fatal("interrupted staging evidence lost", staging)
	}
	// Same approved digest retries without promoting or deleting prior partial work.
	if e = Materialize(context.Background(), project, destination, p); e != nil {
		t.Fatal(e)
	}
	if e = VerifySnapshot(destination, p); e != nil {
		t.Fatal(e)
	}
	if e = Materialize(context.Background(), project, destination, p); e == nil {
		t.Fatal("existing snapshot overwritten")
	}
}
func TestPreparedSnapshotRejectsUnexpectedOrSymlinkedInputs(t *testing.T) {
	for _, mode := range []string{"app", "agent", "fixture", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			project, s := source(t)
			p, e := Prepare(context.Background(), project, s)
			if e != nil {
				t.Fatal(e)
			}
			out := filepath.Join(t.TempDir(), "snapshot")
			if e = Materialize(context.Background(), project, out, p); e != nil {
				t.Fatal(e)
			}
			path := filepath.Join(out, mode, "unexpected.py")
			os.MkdirAll(filepath.Dir(path), 0700)
			if mode == "symlink" {
				os.Symlink(filepath.Join(project, "server.py"), path)
			} else {
				os.WriteFile(path, []byte("unexpected executable input"), 0600)
			}
			if e = VerifySnapshot(out, p); e == nil {
				t.Fatal("unselected snapshot input accepted")
			}
		})
	}
}
func TestPreparedSnapshotCancellationDoesNotPublish(t *testing.T) {
	project, s := source(t)
	p, e := Prepare(context.Background(), project, s)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, p.Digest)
	ctx, cancel := context.WithCancel(context.Background())
	e = materialize(ctx, project, out, p, func(string) error { cancel(); return ctx.Err() })
	if e == nil {
		t.Fatal("cancel ignored")
	}
	if _, e = os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("cancelled snapshot published")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("ordinary cancelled staging not cleaned")
	}
}
