package sourceprep

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProjectVerificationCancellationIsPreserved(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.py"), []byte("print(1)"), 0600)
	plan, err := PrepareProject(context.Background(), dir, ProjectSpec{Files: []string{"app.py"}})
	if err != nil {
		t.Fatal(err)
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	if err = VerifyProjectContext(c, dir, plan); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
