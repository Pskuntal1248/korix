package scenario

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// pathRef is a project-relative path the scenario names, and the field that
// names it.
type pathRef struct{ field, path string }

// referencedPaths lists every project-relative path the scenario names.
func (s *Scenario) referencedPaths() []pathRef {
	var out []pathRef
	add := func(field, p string) {
		if p != "" {
			out = append(out, pathRef{field, p})
		}
	}
	if b := s.App.Build; b != nil {
		add("app.build.context", b.Context)
		if b.Dockerfile != "" {
			add("app.build.dockerfile", filepath.Join(b.Context, b.Dockerfile))
		}
	}
	if c := s.App.Compose; c != nil {
		add("app.compose.file", c.File)
	}
	if d := s.App.Data; d != nil {
		if d.Acknowledged != nil {
			add("app.data.acknowledged.fixture", d.Acknowledged.Fixture)
		}
		if d.Postgres != nil {
			add("app.data.postgres.fixture", d.Postgres.Fixture)
		}
		if d.Seed != nil {
			add("app.data.seed.fixture", d.Seed.Fixture)
		}
		add("app.data.schema", d.Schema)
		add("app.data.fixtures", d.Fixtures)
	}
	if a := s.Agent; a != nil && a.Build != nil {
		add("agent.build.context", a.Build.Context)
		if a.Build.Dockerfile != "" {
			add("agent.build.dockerfile", filepath.Join(a.Build.Context, a.Build.Dockerfile))
		}
	}
	if a := s.Agent; a != nil && a.Runtime == "python" && a.Build == nil {
		add("agent.entrypoint", a.Entrypoint)
	}
	for i, f := range s.Faults {
		if f.Type == FaultSourceOverlay {
			add(fmt.Sprintf("faults[%d].params.patch", i), f.Params["patch"])
		}
		if (f.Type == FaultConfigFailure) && f.Params["file"] != "" && f.Params["file"] != "declared-json" {
			add(fmt.Sprintf("faults[%d].params.file", i), f.Params["file"])
		}
	}
	return out
}

// CheckPaths verifies that every referenced path exists under root AFTER
// resolving symlinks, and that the resolved location is still inside root.
// A lexically clean path such as "data/x" can still escape through a symlink,
// so Validate alone is not enough before files are read or mounted.
func (s *Scenario) CheckPaths(root string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("project root: %w", err)
	}
	realRoot, _ = filepath.Abs(realRoot)
	var ps []Problem
	for _, r := range s.referencedPaths() {
		if !safeRelPath(filepath.ToSlash(r.path)) {
			continue // Validate already reports unsafe paths
		}
		full := filepath.Join(realRoot, filepath.FromSlash(r.path))
		resolved, err := filepath.EvalSymlinks(full)
		if err != nil {
			if os.IsNotExist(err) {
				ps = append(ps, Problem{r.field, fmt.Sprintf("%q does not exist", r.path)})
			} else {
				ps = append(ps, Problem{r.field, fmt.Sprintf("%q: %v", r.path, err)})
			}
			continue
		}
		rel, err := filepath.Rel(realRoot, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			ps = append(ps, Problem{r.field, fmt.Sprintf("%q resolves outside the project through a symlink", r.path)})
		}
	}
	if len(ps) == 0 {
		return nil
	}
	return &ValidationError{Problems: ps}
}
