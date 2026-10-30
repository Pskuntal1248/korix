package agenthost_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Canonicalize only our private test temp root. Production symlink checks are unchanged.
func TestMain(m *testing.M) {
	// Darwin's Unix socket limit is about104bytes. A canonical private
	// child under the short system temp root avoids nested /var/folders paths.
	parent := ""
	if runtime.GOOS == "darwin" {
		parent = "/private/tmp"
	}
	temp, err := os.MkdirTemp(parent, "kx-")
	if err != nil {
		panic(err)
	}
	canonical, err := filepath.EvalSymlinks(temp)
	if err != nil {
		os.RemoveAll(temp)
		panic(err)
	}
	if err = os.Setenv("TMPDIR", canonical); err != nil {
		os.RemoveAll(temp)
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(canonical)
	os.Exit(code)
}
