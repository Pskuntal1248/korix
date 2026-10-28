package sourcerepair

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCandidateClosureAllowsOnlySelectedEditableBytes(t *testing.T) {
	for _, mode := range []string{"editable", "extra", "nested", "symlink", "missing", "immutable"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			os.WriteFile(filepath.Join(root, "Dockerfile"), []byte("FROM scratch"), 0600)
			os.WriteFile(filepath.Join(root, "app.py"), []byte("original"), 0600)
			p, e := Prepare(root, Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}})
			if e != nil {
				t.Fatal(e)
			}
			dst := filepath.Join(t.TempDir(), "source-candidate")
			if e = Materialize(context.Background(), root, dst, p); e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "editable":
				os.WriteFile(filepath.Join(dst, "app.py"), []byte("changed"), 0600)
			case "extra":
				os.WriteFile(filepath.Join(dst, "unexpected.py"), []byte("unselected"), 0600)
			case "nested":
				os.Mkdir(filepath.Join(dst, "other"), 0700)
				os.WriteFile(filepath.Join(dst, "other/input.py"), []byte("unselected"), 0600)
			case "symlink":
				os.Symlink("app.py", filepath.Join(dst, "link.py"))
			case "missing":
				os.Remove(filepath.Join(dst, "app.py"))
			case "immutable":
				os.WriteFile(filepath.Join(dst, "Dockerfile"), []byte("changed"), 0600)
			}
			_, e = VerifyCandidate(dst, p)
			if (e == nil) != (mode == "editable") {
				t.Fatal(mode, e)
			}
			if mode == "extra" || mode == "nested" || mode == "symlink" || mode == "missing" {
				if _, e = InspectRecovery(filepath.Dir(dst), p, []Event{{Stage: "snapshot", SourceSHA256: p.SHA256}}); e == nil {
					t.Fatal("unsafe candidate reopened")
				}
			}

		})
	}
}
