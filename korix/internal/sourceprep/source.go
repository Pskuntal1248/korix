// Package sourceprep prepares an explicitly selected source snapshot. It never
// executes source, package scripts, builds or interpreters during preparation.
package sourceprep

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/application"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Spec struct {
	FixtureFiles []string   `json:"fixture_files,omitempty"`
	BaseImage    string     `json:"base_image"`
	Files        []string   `json:"files"`
	Install      [][]string `json:"install,omitempty"`
	Command      []string   `json:"command"`
	Port         int        `json:"port"`
	AgentFiles   []string   `json:"agent_files"`
	AgentContext string     `json:"agent_context"`
}
type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}
type Plan struct {
	APIVersion string   `json:"api_version"`
	Digest     string   `json:"digest"`
	Dockerfile string   `json:"dockerfile"`
	Files      []File   `json:"files"`
	Spec       Spec     `json:"spec"`
	Executed   bool     `json:"executed"`
	Limits     []string `json:"limits"`
}

var pathRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,240}$`)
var imageRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/:@-]{0,255}$`)

func safe(p string) bool {
	if !pathRE.MatchString(p) || path.IsAbs(p) || path.Clean(p) != p || p == "." || strings.ContainsAny(p, "\\\x00\n\r:") {
		return false
	}
	for _, v := range strings.Split(p, "/") {
		if v == ".." || v == ".git" || v == ".korix" || strings.HasPrefix(v, ".env") || v == "node_modules" || v == ".venv" || v == "korix-results" {
			return false
		}
	}
	lower := strings.ToLower(path.Base(p))
	return !strings.HasSuffix(lower, ".pem") && !strings.HasSuffix(lower, ".key") && !strings.Contains(lower, "credential") && lower != "root.env" && lower != "id_rsa" && lower != "id_ed25519"
}
func read(root *os.Root, p string) ([]byte, error) {
	if !safe(p) {
		return nil, errors.New("source input path excluded")
	}
	parts := strings.Split(p, "/")
	for i := range parts {
		st, e := root.Lstat(strings.Join(parts[:i+1], "/"))
		if e != nil || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("source must not traverse symlinks")
		}
	}
	st, e := root.Lstat(p)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
		return nil, errors.New("bounded regular source file required")
	}
	f, e := root.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if e != nil || len(b) > 8<<20 {
		return nil, errors.New("source file exceeds8MiB")
	}
	return b, nil
}
func Prepare(ctx context.Context, project string, s Spec) (Plan, error) {
	p := Plan{APIVersion: "korix/source-preparation-v1alpha1", Spec: s, Limits: []string{"explicit trusted source selection only; not credential scanning or hostile-code isolation", "commands/base image selected by owner, not inferred", "no build/package execution or runtime compatibility proven", "selected source snapshot only, not registry/base dependency reproducibility"}}
	if !imageRE.MatchString(s.BaseImage) || s.Port < 1 || s.Port > 65535 || len(s.Command) == 0 || len(s.Files) == 0 || len(s.AgentFiles) == 0 || len(s.Files)+len(s.AgentFiles)+len(s.FixtureFiles) > 256 || !safe(s.AgentContext) || len(s.Install) > 8 {
		return p, errors.New("explicit bounded image, source/agent files, command and port required")
	}
	for _, a := range append(s.Install, s.Command) {
		if len(a) == 0 || application.ValidateCommand(a) != nil {
			return p, errors.New("literal bounded install/start argv required")
		}
	}
	root, e := os.OpenRoot(project)
	if e != nil {
		return p, e
	}
	defer root.Close()
	seen := map[string]bool{}
	var total int64
	paths := append(append(append([]string{}, s.Files...), s.AgentFiles...), s.FixtureFiles...)
	sort.Strings(paths)
	hasAgentDockerfile := false
	for _, name := range paths {
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		if seen[name] {
			return p, errors.New("duplicate source input")
		}
		seen[name] = true
		b, e := read(root, name)
		if e != nil {
			return p, e
		}
		total += int64(len(b))
		if total > 32<<20 {
			return p, errors.New("source exceeds32MiB")
		}
		sum := sha256.Sum256(b)
		p.Files = append(p.Files, File{name, hex.EncodeToString(sum[:]), int64(len(b))})
	}
	for _, f := range s.AgentFiles {
		if !strings.HasPrefix(f, s.AgentContext+"/") {
			return p, errors.New("agent input outside selected agent context")
		}
		hasAgentDockerfile = hasAgentDockerfile || f == s.AgentContext+"/Dockerfile"
	}
	if !hasAgentDockerfile {
		return p, errors.New("explicit agent Dockerfile input required")
	}
	var out strings.Builder
	out.WriteString("FROM " + s.BaseImage + "\nWORKDIR /app\n")
	for _, f := range s.Files {
		if f == "Dockerfile" || f == ".dockerignore" {
			return p, errors.New("source collides with generated build metadata")
		}
		copyArgs, _ := json.Marshal([]string{f, "/app/" + f})
		out.WriteString("COPY " + string(copyArgs) + "\n")
	}
	for _, a := range s.Install {
		b, _ := json.Marshal(a)
		out.WriteString("RUN " + string(b) + "\n")
	}
	out.WriteString("EXPOSE " + jsonNumber(s.Port) + "\n")
	b, _ := json.Marshal(s.Command)
	out.WriteString("CMD " + string(b) + "\n")
	p.Dockerfile = out.String()
	b, _ = json.Marshal(p)
	sum := sha256.Sum256(b)
	p.Digest = hex.EncodeToString(sum[:])
	return p, nil
}
func jsonNumber(v int) string { b, _ := json.Marshal(v); return string(b) }

// Materialize re-verifies every selected byte before copying to a new private
// directory. No source directory traversal, implicit COPY . or source mutation.
func Materialize(ctx context.Context, project, destination string, want Plan) error {
	return materialize(ctx, project, destination, want, nil)
}
func materialize(ctx context.Context, project, destination string, want Plan, checkpoint func(string) error) error {
	now, e := Prepare(ctx, project, want.Spec)
	if e != nil || now.Digest != want.Digest {
		return errors.New("selected source changed; prepare and confirm again")
	}
	if _, e = os.Lstat(destination); !os.IsNotExist(e) {
		return errors.New("prepared source destination exists or unavailable")
	}
	final := destination
	destination, e = os.MkdirTemp(filepath.Dir(final), ".prepared-source-stage-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(destination)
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
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			return errors.New("source changed during copy")
		}
		target := filepath.Join(destination, "app", filepath.FromSlash(f.Path))
		for _, fixture := range now.Spec.FixtureFiles {
			if fixture == f.Path {
				target = filepath.Join(destination, "fixtures", filepath.FromSlash(f.Path))
			}
		}
		for _, a := range now.Spec.AgentFiles {
			if a == f.Path {
				target = filepath.Join(destination, "agent", filepath.FromSlash(strings.TrimPrefix(a, now.Spec.AgentContext+"/")))
				break
			}
		}
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return e
		}
		if e = writeSynced(target, b); e != nil {
			return e
		}
		if checkpoint != nil {
			if e = checkpoint("copied"); e != nil {
				return e
			}
		}
	}
	if e = writeSynced(filepath.Join(destination, "app/Dockerfile"), []byte(now.Dockerfile)); e != nil {
		return e
	}
	if e = writeSynced(filepath.Join(destination, "app/.dockerignore"), []byte(".env\n.env.*\n.git\n")); e != nil {
		return e
	}
	if e = VerifySnapshot(destination, now); e != nil {
		return e
	}
	dirs := []string{}
	if e = filepath.WalkDir(destination, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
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
	if checkpoint != nil {
		if e = checkpoint("prepared"); e != nil {
			return e
		}
	}
	if _, e = os.Lstat(final); !os.IsNotExist(e) {
		return errors.New("prepared source destination appeared")
	}
	if e = os.Rename(destination, final); e != nil {
		return e
	}
	return syncDirectory(filepath.Dir(final))
}
func writeSynced(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	return errors.Join(e, f.Close())
}
func syncDirectory(path string) error {
	d, e := os.Open(path)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}

func VerifySnapshot(dir string, p Plan) error {
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("prepared source snapshot must be real directory")
	}
	allowed := map[string]bool{"app/Dockerfile": true, "app/.dockerignore": true}
	for _, f := range p.Files {
		allowed[snapshotTarget(p, f.Path)] = true
	}
	count := 0
	visited := 0
	if e = filepath.WalkDir(dir, func(name string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		visited++
		if visited > 1024 {
			return errors.New("prepared snapshot exceeds traversal bound")
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("snapshot symlink excluded")
		}
		if d.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(dir, name)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if !allowed[rel] {
			return errors.New("unexpected prepared snapshot input")
		}
		count++
		return nil
	}); e != nil {
		return e
	}
	if count != len(allowed) {
		return errors.New("prepared snapshot selected inputs missing")
	}

	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	for _, f := range p.Files {
		target := "app/" + f.Path
		for _, fixture := range p.Spec.FixtureFiles {
			if fixture == f.Path {
				target = "fixtures/" + f.Path
			}
		}
		for _, a := range p.Spec.AgentFiles {
			if a == f.Path {
				target = "agent/" + strings.TrimPrefix(a, p.Spec.AgentContext+"/")
			}
		}
		b, e := read(root, target)
		if e != nil {
			return e
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			return errors.New("source snapshot changed")
		}
	}
	b, e := read(root, "app/Dockerfile")
	if e != nil || string(b) != p.Dockerfile {
		return errors.New("generated Dockerfile changed")
	}
	b, e = read(root, "app/.dockerignore")
	if e != nil || string(b) != ".env\n.env.*\n.git\n" {
		return errors.New("snapshot ignore metadata changed")
	}
	return nil
}

func snapshotTarget(p Plan, name string) string {
	for _, v := range p.Spec.AgentFiles {
		if v == name {
			return "agent/" + strings.TrimPrefix(name, p.Spec.AgentContext+"/")
		}
	}
	for _, v := range p.Spec.FixtureFiles {
		if v == name {
			return "fixtures/" + name
		}
	}
	return "app/" + name
}
