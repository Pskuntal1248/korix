package sourceprep

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func projectFiles(t *testing.T) (string, ProjectSpec) {
	t.Helper()
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "app"), 0700)
	os.WriteFile(filepath.Join(root, "compose.yaml"), []byte("reviewed compose"), 0600)
	os.WriteFile(filepath.Join(root, "app/Dockerfile"), []byte("FROM scratch\n"), 0600)
	return root, ProjectSpec{Files: []string{"compose.yaml", "app/Dockerfile"}}
}
func TestProjectSnapshotExactSelectionAndRefusal(t *testing.T) {
	root, s := projectFiles(t)
	p, e := PrepareProject(context.Background(), root, s)
	if e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(t.TempDir(), p.Digest)
	if e = MaterializeProject(context.Background(), root, dst, p); e != nil {
		t.Fatal(e)
	}
	if e = VerifyProject(dst, p); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(root, "compose.yaml"), []byte("changed original"), 0600)
	if e = VerifyProject(dst, p); e != nil {
		t.Fatal("original changes mutated snapshot", e)
	}
	if e = MaterializeProject(context.Background(), root, filepath.Join(t.TempDir(), p.Digest), p); e == nil {
		t.Fatal("stale project copied")
	}
	if e = MaterializeProject(context.Background(), dst, dst, p); e == nil {
		t.Fatal("overwrite allowed")
	}
	os.WriteFile(filepath.Join(dst, "extra"), []byte("unexpected"), 0600)
	if e = VerifyProject(dst, p); e == nil {
		t.Fatal("extra input allowed")
	}
	os.Remove(filepath.Join(dst, "extra"))
	os.Symlink("compose.yaml", filepath.Join(dst, "link"))
	if e = VerifyProject(dst, p); e == nil {
		t.Fatal("symlink allowed")
	}
	os.Remove(filepath.Join(dst, "link"))
	forged := p
	forged.Files = append(append([]File{}, p.Files...), File{Path: "extra"})
	if e = VerifyProject(dst, forged); e == nil {
		t.Fatal("plan/file mismatch allowed")
	}
	for _, files := range [][]string{{"compose.yaml", "compose.yaml"}, {"../escape"}, {".env"}} {
		if _, e = PrepareProject(context.Background(), root, ProjectSpec{Files: files}); e == nil {
			t.Fatal("excluded selection", files)
		}
	}
	os.Symlink("compose.yaml", filepath.Join(root, "linked.yaml"))
	if _, e = PrepareProject(context.Background(), root, ProjectSpec{Files: []string{"linked.yaml"}}); e == nil {
		t.Fatal("linked source allowed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = PrepareProject(ctx, root, s); e == nil {
		t.Fatal("cancel ignored")
	}
}
func TestKilledProjectSnapshotWriterCanRetryConfirmedDigest(t *testing.T) {
	if root := os.Getenv("KORIX_PROJECT_CHILD"); root != "" {
		p, e := PrepareProject(context.Background(), root, ProjectSpec{Files: []string{"compose.yaml", "app/Dockerfile"}})
		if e != nil {
			os.Exit(3)
		}
		materializeProject(context.Background(), root, os.Getenv("KORIX_PROJECT_DEST"), p, func() error {
			os.WriteFile(os.Getenv("KORIX_PROJECT_READY"), []byte("ready"), 0600)
			for {
				time.Sleep(time.Second)
			}
		})
		os.Exit(4)
	}
	root, s := projectFiles(t)
	p, e := PrepareProject(context.Background(), root, s)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	dst := filepath.Join(dir, p.Digest)
	ready := filepath.Join(dir, "ready")
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilledProjectSnapshotWriterCanRetryConfirmedDigest$")
	cmd.Env = append(os.Environ(), "KORIX_PROJECT_CHILD="+root, "KORIX_PROJECT_DEST="+dst, "KORIX_PROJECT_READY="+ready)
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e = os.Stat(ready); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not copy")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cmd.Process.Kill()
	cmd.Wait()
	if _, e = os.Stat(dst); !os.IsNotExist(e) {
		t.Fatal("partial snapshot published")
	}
	entries, _ := os.ReadDir(dir)
	n := 0
	for _, v := range entries {
		if strings.HasPrefix(v.Name(), ".project-snapshot-stage-") {
			n++
		}
	}
	if n != 1 {
		t.Fatal("staging lost", n)
	}
	if e = MaterializeProject(context.Background(), root, dst, p); e != nil {
		t.Fatal(e)
	}
	if e = VerifyProject(dst, p); e != nil {
		t.Fatal(e)
	}
}
