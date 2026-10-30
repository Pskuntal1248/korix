package sourceprep

// Explicit whole-project snapshots preserve reviewed relative paths and existing
// build metadata. They do not generate or execute Compose, source or commands.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
)

type ProjectSpec struct {
	Files []string `json:"files"`
}
type ProjectPlan struct {
	APIVersion string      `json:"api_version"`
	Digest     string      `json:"digest"`
	Files      []File      `json:"files"`
	Spec       ProjectSpec `json:"spec"`
	Executed   bool        `json:"executed"`
}

func PrepareProject(ctx context.Context, dir string, s ProjectSpec) (ProjectPlan, error) {
	p := ProjectPlan{APIVersion: "korix/project-snapshot-v1alpha1", Spec: s}
	if len(s.Files) < 1 || len(s.Files) > 256 {
		return p, errors.New("explicit1..256 project files required")
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return p, e
	}
	defer root.Close()
	names := append([]string{}, s.Files...)
	sort.Strings(names)
	total := 0
	for i, name := range names {
		if e = ctx.Err(); e != nil {
			return p, e
		}
		if i > 0 && name == names[i-1] {
			return p, errors.New("duplicate project input")
		}
		b, e := read(root, name)
		if e != nil {
			return p, e
		}
		total += len(b)
		if total > 32<<20 {
			return p, errors.New("project snapshot exceeds32MiB")
		}
		h := sha256.Sum256(b)
		p.Files = append(p.Files, File{Path: name, SHA256: hex.EncodeToString(h[:]), Bytes: int64(len(b))})
	}
	// Canonical sorted selection avoids a different identity for mere list order.
	p.Spec.Files = names
	raw, _ := json.Marshal(p)
	h := sha256.Sum256(raw)
	p.Digest = hex.EncodeToString(h[:])
	return p, nil
}
func VerifyProject(dir string, p ProjectPlan) error {
	return VerifyProjectContext(context.Background(), dir, p)
}

func VerifyProjectContext(ctx context.Context, dir string, p ProjectPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now, e := PrepareProject(ctx, dir, p.Spec)
	a, _ := json.Marshal(now)
	b, _ := json.Marshal(p)
	if e != nil || !bytes.Equal(a, b) {
		return errors.New("project snapshot changed")
	}
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("project snapshot root excluded")
	}
	allowed := map[string]bool{}
	for _, v := range p.Files {
		allowed[v.Path] = true
	}
	count, visited := 0, 0
	e = filepath.WalkDir(dir, func(name string, d os.DirEntry, e error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e != nil {
			return e
		}
		visited++
		if visited > 1024 || d.Type()&os.ModeSymlink != 0 {
			return errors.New("snapshot traversal bound or symlink")
		}
		if d.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(dir, name)
		if e != nil {
			return e
		}
		if !allowed[filepath.ToSlash(rel)] {
			return errors.New("unexpected project input")
		}
		count++
		return nil
	})
	if e != nil {
		return e
	}
	if count != len(allowed) {
		return errors.New("project snapshot missing input")
	}
	return nil
}
func MaterializeProject(ctx context.Context, project, destination string, want ProjectPlan) error {
	return materializeProject(ctx, project, destination, want, nil)
}
func materializeProject(ctx context.Context, project, destination string, want ProjectPlan, checkpoint func() error) error {
	now, e := PrepareProject(ctx, project, want.Spec)
	if e != nil || now.Digest != want.Digest {
		return errors.New("project changed; confirm new snapshot")
	}
	if _, e = os.Lstat(destination); !os.IsNotExist(e) {
		return errors.New("project destination exists or unavailable")
	}
	stage, e := os.MkdirTemp(filepath.Dir(destination), ".project-snapshot-stage-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	root, e := os.OpenRoot(project)
	if e != nil {
		return e
	}
	defer root.Close()
	for _, f := range now.Files {
		if e = ctx.Err(); e != nil {
			return e
		}
		b, e := read(root, f.Path)
		if e != nil {
			return e
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != f.SHA256 {
			return errors.New("project changed during copy")
		}
		target := filepath.Join(stage, filepath.FromSlash(f.Path))
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return e
		}
		if e = writeSynced(target, b); e != nil {
			return e
		}
		if checkpoint != nil {
			if e = checkpoint(); e != nil {
				return e
			}
		}
	}
	if e = VerifyProjectContext(ctx, stage, now); e != nil {
		return e
	}
	dirs := []string{}
	if e = filepath.WalkDir(stage, func(name string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			dirs = append(dirs, name)
		}
		return nil
	}); e != nil {
		return e
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, d := range dirs {
		if e = syncDirectory(d); e != nil {
			return e
		}
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if _, e = os.Lstat(destination); !os.IsNotExist(e) {
		return errors.New("project destination appeared")
	}
	if e = os.Rename(stage, destination); e != nil {
		return e
	}
	return syncDirectory(filepath.Dir(destination))
}
