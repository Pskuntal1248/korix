// Package sourcerepair owns explicit private per-run source candidates.
package sourcerepair

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Config struct {
	Service  string   `yaml:"service,omitempty" json:"service,omitempty"`
	Inputs   []string `yaml:"inputs" json:"inputs"`
	Editable []string `yaml:"editable" json:"editable"`
}
type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}
type Plan struct {
	Config Config `json:"config"`
	Files  []File `json:"files"`
	SHA256 string `json:"sha256"`
}
type Event struct {
	Stage        string `json:"stage"`
	Sequence     int    `json:"sequence"`
	SourceSHA256 string `json:"source_sha256"`
	ImageID      string `json:"image_id,omitempty"`
}

func Safe(s string) bool {
	return regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,200}$`).MatchString(s) && path.Clean(s) == s && !strings.HasPrefix(s, "../") && !strings.HasPrefix(s, "/") && !strings.Contains(s, "/.git") && !strings.Contains(s, ".env")
}
func Read(root, name string) ([]byte, error) {
	if !Safe(name) {
		return nil, errors.New("source path excluded")
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	parts := strings.Split(name, "/")
	for i := range parts {
		st, e := r.Lstat(strings.Join(parts[:i+1], "/"))
		if e != nil || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("source symlink or missing path")
		}
	}
	f, e := r.Open(name)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return nil, errors.New("regular source required")
	}
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil || len(b) > 65536 {
		return nil, errors.New("source file exceeds64KiB")
	}
	return b, nil
}
func Prepare(root string, c Config) (Plan, error) {
	p := Plan{Config: c, Files: []File{}}
	if len(c.Inputs) < 2 || len(c.Inputs) > 64 || len(c.Editable) < 1 || len(c.Editable) > 8 {
		return p, errors.New("explicit bounded source inputs/editable files required")
	}
	seen := map[string]bool{}
	var total int
	for _, name := range c.Inputs {
		if seen[name] {
			return p, errors.New("duplicate source input")
		}
		seen[name] = true
		b, e := Read(root, name)
		if e != nil {
			return p, e
		}
		total += len(b)
		if total > 1<<20 {
			return p, errors.New("source snapshot exceeds1MiB")
		}
		h := sha256.Sum256(b)
		p.Files = append(p.Files, File{name, hex.EncodeToString(h[:]), len(b)})
	}
	if !seen["Dockerfile"] {
		return p, errors.New("explicit Dockerfile input required")
	}
	ed := map[string]bool{}
	for _, name := range c.Editable {
		ext := path.Ext(name)
		if !seen[name] || ed[name] || (ext != ".py" && ext != ".js" && ext != ".go" && ext != ".ts") {
			return p, errors.New("editable inputs require explicit source file, not build metadata")
		}
		ed[name] = true
	}
	sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Path < p.Files[j].Path })
	b, _ := json.Marshal(p)
	h := sha256.Sum256(b)
	p.SHA256 = hex.EncodeToString(h[:])
	return p, nil
}
func (p Plan) Allows(name string) bool {
	for _, x := range p.Config.Editable {
		if x == name {
			return true
		}
	}
	return false
}
func Materialize(ctx context.Context, root, dest string, p Plan) error {
	now, e := Prepare(root, p.Config)
	if e != nil || now.SHA256 != p.SHA256 {
		return errors.New("source inputs changed")
	}
	if e = os.Mkdir(dest, 0700); e != nil {
		return e
	}
	for _, f := range p.Files {
		if e = ctx.Err(); e != nil {
			return e
		}
		b, e := Read(root, f.Path)
		if e != nil {
			return e
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != f.SHA256 {
			return errors.New("source changed during snapshot")
		}
		target := filepath.Join(dest, filepath.FromSlash(f.Path))
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return e
		}
		if e = os.WriteFile(target, b, 0600); e != nil {
			return e
		}
	}
	return nil
}

// Summary exposes only bounded process facts, not source names, bytes or images.
type Summary struct {
	Configured              bool `json:"configured"`
	Snapshot                bool `json:"snapshot"`
	Builds                  int  `json:"builds"`
	Deployments             int  `json:"deployments"`
	LastDeploymentConfirmed bool `json:"last_deployment_confirmed"`
	EvidenceFailed          bool `json:"evidence_failed"`
}
