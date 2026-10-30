package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Discovery reads metadata only, never executes commands or resolves packages.
// It does not infer a runnable service from a language or file extension.
type Evidence struct {
	Path        string   `json:"path"`
	Kind        string   `json:"kind"`
	SHA256      string   `json:"sha256"`
	ScriptNames []string `json:"script_names,omitempty"`
}
type Discovery struct {
	APIVersion string     `json:"api_version"`
	Evidence   []Evidence `json:"evidence"`
	Issues     []string   `json:"issues"`
	Complete   bool       `json:"scan_complete"`
	Runnable   bool       `json:"runnable"`
}
type ScanPolicy struct {
	MaxEntries       int
	MaxMetadataBytes int64
}

func DefaultScanPolicy() ScanPolicy { return ScanPolicy{100000, 32 << 20} }

var markers = map[string]string{
	"package.json": "node.manifest", "package-lock.json": "node.lock", "pnpm-lock.yaml": "node.lock", "yarn.lock": "node.lock",
	"pyproject.toml": "python.manifest", "requirements.txt": "python.dependencies", "Pipfile": "python.manifest", "poetry.lock": "python.lock", "uv.lock": "python.lock",
	"go.mod": "go.module", "go.work": "go.workspace", "Cargo.toml": "rust.manifest", "Cargo.lock": "rust.lock",
	"pom.xml": "java.maven", "build.gradle": "jvm.gradle", "build.gradle.kts": "jvm.gradle", "settings.gradle": "jvm.workspace", "settings.gradle.kts": "jvm.workspace",
	"Gemfile": "ruby.manifest", "composer.json": "php.manifest", "mix.exs": "elixir.manifest", "pubspec.yaml": "dart.manifest",
	"Dockerfile": "docker.build", "compose.yaml": "compose.manifest", "compose.yml": "compose.manifest", "docker-compose.yaml": "compose.manifest", "docker-compose.yml": "compose.manifest",
}

func marker(name string) string {
	if v := markers[name]; v != "" {
		return v
	}
	switch {
	case strings.HasSuffix(name, ".csproj"), strings.HasSuffix(name, ".fsproj"), strings.HasSuffix(name, ".sln"):
		return "dotnet.manifest"
	case strings.HasPrefix(name, "Dockerfile."):
		return "docker.build"
	}
	return ""
}

var skipped = map[string]bool{".git": true, "node_modules": true, ".venv": true, "venv": true, "vendor": true, "target": true, "korix-results": true}

func Discover(ctx context.Context, root string, p ScanPolicy) (Discovery, error) {
	out := Discovery{APIVersion: "korix/discovery-v1alpha1", Complete: true, Evidence: []Evidence{}, Issues: []string{}}
	if p.MaxEntries <= 0 || p.MaxMetadataBytes <= 0 {
		return out, fmt.Errorf("positive scan budgets required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return out, err
	}
	st, err := os.Lstat(abs)
	if err != nil {
		return out, err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return out, fmt.Errorf("project must be a real directory")
	}
	rootFS, err := os.OpenRoot(abs)
	if err != nil {
		return out, err
	}
	defer rootFS.Close()
	count := 0
	var bytes int64
	err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		count++
		if count > p.MaxEntries {
			out.Complete = false
			out.Issues = append(out.Issues, "scan entry budget exceeded")
			return fs.SkipAll
		}
		rel, _ := filepath.Rel(abs, path)
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			out.Issues = append(out.Issues, "symlink not followed: "+rel)
			return nil
		}
		if d.IsDir() {
			if path != abs && skipped[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		kind := marker(d.Name())
		if kind == "" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			out.Issues = append(out.Issues, "nonregular metadata skipped: "+rel)
			return nil
		}
		if info.Size() > p.MaxMetadataBytes-bytes {
			out.Complete = false
			out.Issues = append(out.Issues, "metadata byte budget exceeded: "+rel)
			return fs.SkipAll
		}
		f, err := rootFS.Open(rel)
		if err != nil {
			return err
		}
		opened, se := f.Stat()
		if se != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
			f.Close()
			return fmt.Errorf("metadata changed during scan: %s", rel)
		}
		b, err := io.ReadAll(io.LimitReader(f, p.MaxMetadataBytes-bytes+1))
		ce := f.Close()
		if err != nil {
			return err
		}
		if ce != nil {
			return ce
		}
		bytes += int64(len(b))
		if bytes > p.MaxMetadataBytes {
			out.Complete = false
			out.Issues = append(out.Issues, "metadata grew beyond byte budget")
			return fs.SkipAll
		}
		sum := sha256.Sum256(b)
		ev := Evidence{Path: rel, Kind: kind, SHA256: hex.EncodeToString(sum[:])}
		if kind == "node.manifest" {
			var m struct {
				Scripts map[string]json.RawMessage `json:"scripts"`
			}
			if json.Unmarshal(b, &m) != nil {
				out.Issues = append(out.Issues, "invalid package.json: "+rel)
			} else {
				for k := range m.Scripts {
					ev.ScriptNames = append(ev.ScriptNames, k)
				}
				sort.Strings(ev.ScriptNames)
			}
		}
		out.Evidence = append(out.Evidence, ev)
		return nil
	})
	if err != nil {
		return out, err
	}
	sort.Slice(out.Evidence, func(i, j int) bool { return out.Evidence[i].Path < out.Evidence[j].Path })
	out.Issues = append(out.Issues, "metadata is evidence only; build/start, topology, ports, readiness and business checks need preparation and baseline verification")
	return out, nil
}

func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
