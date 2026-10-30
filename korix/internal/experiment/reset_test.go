package experiment

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetFixture(t *testing.T) (ResetContract, string) {
	t.Helper()
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "app.py"), []byte("print(1)\n"), 0600)
	p, e := sourceprep.PrepareProject(context.Background(), root, sourceprep.ProjectSpec{Files: []string{"app.py"}})
	if e != nil {
		t.Fatal(e)
	}
	hash := strings.Repeat("a", 64)
	return ResetContract{Project: p, Images: map[string]string{"agent": "sha256:" + hash, "app": "sha256:" + hash}, Data: map[string]string{"db": hash}, ScenarioSHA256: hash, PolicySHA256: hash}, root
}
func TestResetContractRejectsTagsAndIncompleteRuntime(t *testing.T) {
	r, _ := resetFixture(t)
	if e := r.Validate(); e != nil {
		t.Fatal(e)
	}
	if e := r.VerifyRuntime(r.Images, r.Data); e != nil {
		t.Fatal(e)
	}
	if e := r.VerifyRuntime(map[string]string{"agent": r.Images["agent"]}, r.Data); e == nil {
		t.Fatal("missing app")
	}
	r.Images["app"] = "latest"
	if r.Validate() == nil {
		t.Fatal("tag accepted")
	}
}
func TestResetProjectRefusesChangedOrExtraFiles(t *testing.T) {
	r, root := resetFixture(t)
	if e := r.VerifyProject(context.Background(), root); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(root, "extra"), []byte("x"), 0600)
	if r.VerifyProject(context.Background(), root) == nil {
		t.Fatal("extra input accepted")
	}
	os.Remove(filepath.Join(root, "extra"))
	os.WriteFile(filepath.Join(root, "app.py"), []byte("print(2)\n"), 0600)
	if r.VerifyProject(context.Background(), root) == nil {
		t.Fatal("changed source accepted")
	}
}
func TestResetDataMustMatchExactly(t *testing.T) {
	r, _ := resetFixture(t)
	if r.VerifyRuntime(r.Images, nil) == nil {
		t.Fatal("missing data accepted")
	}
	if r.VerifyRuntime(r.Images, map[string]string{"db": strings.Repeat("b", 64)}) == nil {
		t.Fatal("changed data accepted")
	}
}

type resetReader struct {
	images map[string]string
	err    error
	calls  int
}

func (r *resetReader) ReadResetImages(context.Context) (map[string]string, error) {
	r.calls++
	return r.images, r.err
}
func TestResetContractUsesBackendReadback(t *testing.T) {
	r, _ := resetFixture(t)
	reader := &resetReader{images: r.Images}
	if err := r.VerifyBackendImages(context.Background(), reader); err != nil || reader.calls != 1 {
		t.Fatal(err, reader.calls)
	}
	reader.images = map[string]string{"agent": r.Images["agent"], "app": "sha256:" + strings.Repeat("b", 64)}
	if r.VerifyBackendImages(context.Background(), reader) == nil {
		t.Fatal("drift accepted")
	}
	reader.images = map[string]string{"agent": r.Images["agent"]}
	if r.VerifyBackendImages(context.Background(), reader) == nil {
		t.Fatal("partial inventory accepted")
	}
	reader.err = context.DeadlineExceeded
	if r.VerifyBackendImages(context.Background(), reader) == nil {
		t.Fatal("readback error accepted")
	}
	if r.VerifyBackendImages(context.Background(), nil) == nil {
		t.Fatal("missing reader accepted")
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	calls := reader.calls
	if r.VerifyBackendImages(c, reader) == nil || calls != reader.calls {
		t.Fatal("cancelled verification did effects")
	}
}
