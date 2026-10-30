package agenthost_test

import (
	"os"
	"path/filepath"
	"testing"
)

// Canonicalize only our private test temp root. Production symlink checks are unchanged.
func TestMain(m *testing.M) {
	temp, err := os.MkdirTemp("", "korix-tests-")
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
