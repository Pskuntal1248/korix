package filelock

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSecondLockFailsWhileHeldAndSucceedsAfterRelease(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".owner.lock")
	first, err := OpenLocked(p, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = OpenLocked(p, os.O_CREATE|os.O_RDWR, 0600); err == nil {
		t.Fatal("second exclusive lock succeeded while held")
	}
	if err = Unlock(first); err != nil {
		t.Fatal(err)
	}
	second, err := OpenLocked(p, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	if err = Unlock(second); err != nil {
		t.Fatal(err)
	}
}

func TestLockSurvivesWriterAndBlocksOtherHandle(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".runtime.lock")
	held, err := OpenLocked(p, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer Unlock(held)
	if _, err = held.WriteString("owner\n"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		f, err := OpenLocked(p, os.O_CREATE|os.O_RDWR, 0600)
		if err == nil {
			err = Unlock(f)
		}
		done <- err
	}()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("concurrent lock acquired while held")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("non-blocking lock attempt hung")
	}
}

func TestValidatedOpenRefusesDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, err := OpenValidated(dir, os.O_RDONLY, 0); err == nil {
		t.Fatal("directory accepted as lock file")
	}
}

func TestSymlinkTargetRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs privileges on Windows; the reparse check there is covered by the handle validation gate on his machine")
	}
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, ".owner.lock")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenLocked(link, os.O_RDWR, 0); err == nil {
		t.Fatal("lock through a symlink accepted")
	}
	if _, err := OpenValidated(link, os.O_RDONLY, 0); err == nil {
		t.Fatal("validated open through a symlink accepted")
	}
}

// TestUnlinkWhileHeldBreaksMutualExclusion pins the documented hazard: a
// lock file removed while held no longer excludes a recreated path. The
// rule this protects is "never delete a held lock file".
func TestUnlinkWhileHeldBreaksMutualExclusion(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".owner.lock")
	held, err := OpenLocked(p, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer Unlock(held)
	if err = os.Remove(p); err != nil {
		t.Fatal(err)
	}
	second, err := OpenLocked(p, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatalf("expected recreated path to lock independently: %v", err)
	}
	_ = Unlock(second)
}
