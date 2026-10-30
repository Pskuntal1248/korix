package application

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, root, path, body string) {
	t.Helper()
	p := filepath.Join(root, path)
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestMixedRepoReadOnlyDiscovery(t *testing.T) {
	r := t.TempDir()
	put(t, r, "web/package.json", `{"scripts":{"start":"touch SECRET_DONT_RUN","postinstall":"echo password"},"workspaces":["../api"]}`)
	put(t, r, "api/pyproject.toml", "[project]\nname='api'")
	put(t, r, "worker/go.mod", "module sample")
	put(t, r, "compose.yaml", "services: {}")
	put(t, r, ".env", "SECRET_DONT_READ")
	put(t, r, "node_modules/leak/package.json", "{}")
	os.Symlink("/etc/passwd", filepath.Join(r, "Dockerfile"))
	d, e := Discover(context.Background(), r, DefaultScanPolicy())
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(d)
	if len(d.Evidence) != 4 || d.Runnable || !d.Complete {
		t.Fatal(string(b))
	}
	if strings.Contains(string(b), "SECRET_DONT") || strings.Contains(string(b), "password") {
		t.Fatal("metadata contents leaked")
	}
	if len(d.Evidence[2].ScriptNames) != 2 {
		t.Fatal(d)
	}
}
func TestDiscoveryBudgetsAndCancel(t *testing.T) {
	r := t.TempDir()
	put(t, r, "package.json", "{}")
	d, e := Discover(context.Background(), r, ScanPolicy{10, 1})
	if e != nil || d.Complete {
		t.Fatal(d, e)
	}
	d, e = Discover(context.Background(), r, ScanPolicy{1, 10})
	if e != nil || d.Complete {
		t.Fatal(d, e)
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = Discover(c, r, DefaultScanPolicy()); e == nil {
		t.Fatal("ignored cancel")
	}
}
