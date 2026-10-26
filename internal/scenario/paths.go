package scenario

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// referencedPaths lists every project-relative path the scenario names.
func (s *Scenario) referencedPaths() []Problem {
	var out []Problem
	add := func(field, p string) {
		if p != "" {
			out = append(out, Problem{field, p})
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
		add("app.data.schema", d.Schema)
		add("app.data.fixtures", d.Fixtures)
	}
	if a := s.Agent; a != nil && a.Runtime == "python" {
		add("agent.entrypoint", a.Entrypoint)
	}
	for i, f := range s.Faults {
		if (f.Type == FaultSourceOverlay || f.Type == FaultConfigFailure) && f.Params["file"] != "" {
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
		if !safeRelPath(filepath.ToSlash(r.Msg)) {
			continue // Validate already reports unsafe paths
		}
		full := filepath.Join(realRoot, filepath.FromSlash(r.Msg))
		resolved, err := filepath.EvalSymlinks(full)
		if err != nil {
			if os.IsNotExist(err) {
				ps = append(ps, Problem{r.Field, fmt.Sprintf("%q does not exist", r.Msg)})
			} else {
				ps = append(ps, Problem{r.Field, fmt.Sprintf("%q: %v", r.Msg, err)})
			}
			continue
		}
		rel, err := filepath.Rel(realRoot, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			ps = append(ps, Problem{r.Field, fmt.Sprintf("%q resolves outside the project through a symlink", r.Msg)})
		}
	}
	if len(ps) == 0 {
		return nil
	}
	return &ValidationError{Problems: ps}
}
