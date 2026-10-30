package repoinfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	maxScanEntries = 100000
	maxFileBytes   = 1 << 20  // per content-read file
	maxTotalBytes  = 32 << 20 // all content reads
	maxFiles       = 256      // proposed snapshot files, matches sourceprep
	maxTotalFileSz = 32 << 20
)

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, ".venv": true, "venv": true,
	"vendor": true, "target": true, "korix-results": true, "__pycache__": true,
	"dist": true, "build": true, ".idea": true, ".vscode": true, "bin": true,
}

var unsafeBase = regexp.MustCompile(`(?i)(^|\.)(pem|key)$|credential|^root\.env$|^id_rsa$|^id_ed25519$`)

func unsafeName(rel string) bool {
	if strings.ContainsAny(rel, "\\\x00\n\r:") {
		return true
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." || seg == ".git" || strings.HasPrefix(seg, ".env") {
			return true
		}
	}
	return unsafeBase.MatchString(path.Base(rel))
}

// scanRepo walks root with the same containment rules as source preparation:
// no symlink traversal, skipped dependency/build directories, excluded
// secret-looking names, bounded entries and bytes. Marker and small source
// files are read into memory for evidence extraction.
func scanRepo(ctx context.Context, root string) (*scan, error) {
	s := &scan{content: map[string][]byte{}, entryBudget: maxScanEntries, byteBudget: maxTotalBytes}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("project must be a real directory")
	}
	rfs, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	defer rfs.Close()
	count := 0
	err = filepath.WalkDir(abs, func(p string, d os.DirEntry, werr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if werr != nil {
			return werr
		}
		count++
		if count > s.entryBudget {
			return fmt.Errorf("scan entry budget %d exceeded", s.entryBudget)
		}
		rel, _ := filepath.Rel(abs, p)
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil // never follow symlinks
		}
		if d.IsDir() {
			if p != abs && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		if unsafeName(rel) {
			return nil
		}
		if len(s.files) < maxFiles && s.totalBytes+info.Size() <= maxTotalFileSz {
			s.files = append(s.files, rel)
			s.totalBytes += info.Size()
		}
		if !wantContent(rel) || info.Size() > maxFileBytes {
			return nil
		}
		if s.byteBudget <= 0 {
			s.truncated = append(s.truncated, rel)
			return nil
		}
		b, err := readBounded(rfs, rel, s.byteBudget)
		if err != nil {
			return nil
		}
		s.byteBudget -= int64(len(b))
		s.content[rel] = b
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(s.files)
	return s, nil
}

func readBounded(root *os.Root, rel string, budget int64) ([]byte, error) {
	parts := strings.Split(rel, "/")
	for i := range parts {
		st, e := root.Lstat(strings.Join(parts[:i+1], "/"))
		if e != nil || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("symlink traversal refused")
		}
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, budget))
}

func (s *scan) has(name string) bool { _, ok := s.content[name]; return ok }

func (s *scan) text(name string) string { return string(s.content[name]) }

// grep returns up to max matching lines as "path:line" evidence strings.
func (s *scan) grep(re *regexp.Regexp, max int) []string {
	var out []string
	names := make([]string, 0, len(s.content))
	for n := range s.content {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for i, line := range strings.Split(s.text(n), "\n") {
			if re.MatchString(line) {
				out = append(out, fmt.Sprintf("%s:%d: %s", n, i+1, strings.TrimSpace(line)))
				if len(out) >= max {
					return out
				}
			}
		}
	}
	return out
}

// byExt returns scanned file names with one of the given extensions.
func (s *scan) byExt(exts ...string) []string {
	var out []string
	for _, f := range s.files {
		for _, e := range exts {
			if strings.HasSuffix(f, e) {
				out = append(out, f)
			}
		}
	}
	return out
}

func (s *scan) basenames(name string) []string {
	var out []string
	for _, f := range s.files {
		if path.Base(f) == name {
			out = append(out, f)
		}
	}
	return out
}

// wantContent selects which files are read for evidence: dependency
// manifests, version pins, entry scripts, Docker/compose metadata, SQL
// schemas and small source files in the root two levels.
func wantContent(rel string) bool {
	base := path.Base(rel)
	switch base {
	case "requirements.txt", "pyproject.toml", "Pipfile", "setup.py", "setup.cfg",
		"runtime.txt", ".python-version", "manage.py", "wsgi.py", "asgi.py",
		"app.py", "main.py", "application.py",
		"package.json", "package-lock.json", "Dockerfile", "Containerfile",
		"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml",
		"go.mod", "schema.sql", "Procfile", "Makefile":
		return true
	}
	if strings.HasPrefix(base, "Dockerfile.") {
		return true
	}
	depth := strings.Count(rel, "/")
	switch {
	case strings.HasSuffix(rel, ".py") && depth <= 2,
		strings.HasSuffix(rel, ".sql") && depth <= 3,
		strings.HasSuffix(rel, ".js") && depth <= 2 && !strings.Contains(rel, "test"),
		strings.HasSuffix(rel, ".go") && depth <= 3:
		return true
	}
	return false
}
