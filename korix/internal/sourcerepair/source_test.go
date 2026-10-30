package sourcerepair

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestExplicitPrivateSnapshotAndInputPin(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "Dockerfile"), []byte("FROM scratch\nCOPY app.py /app.py\n"), 0600)
	os.WriteFile(filepath.Join(root, "app.py"), []byte("print('original')\n"), 0600)
	c := Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}
	p, e := Prepare(root, c)
	if e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(t.TempDir(), "candidate")
	if e = Materialize(context.Background(), root, dest, p); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(dest, "app.py"), []byte("changed"), 0600)
	b, _ := os.ReadFile(filepath.Join(root, "app.py"))
	if string(b) != "print('original')\n" {
		t.Fatal("original changed")
	}
	os.WriteFile(filepath.Join(root, "app.py"), []byte("changed"), 0600)
	if e = Materialize(context.Background(), root, filepath.Join(t.TempDir(), "new"), p); e == nil {
		t.Fatal("stale plan accepted")
	}
	c.Editable = []string{"Dockerfile"}
	if _, e = Prepare(root, c); e == nil {
		t.Fatal("build metadata editable")
	}
	for _, name := range []string{"../outside", "/absolute", "a/../app.py", ".env", "x/.git/a"} {
		if _, e = Read(root, name); e == nil {
			t.Fatal(name)
		}
	}
	os.Symlink("app.py", filepath.Join(root, "link.py"))
	if _, e = Read(root, "link.py"); e == nil {
		t.Fatal("symlink accepted")
	}
}
