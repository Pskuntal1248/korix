package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Protect controller artifacts against COPY of a build context. Ignore rules
// are not a security boundary; outputs must be outside both context trees.
func checkOutputIsolation(s *scenario.Scenario, project, output string) error {
	root, err := filepath.EvalSymlinks(project)
	if err != nil {
		return err
	}
	root, _ = filepath.Abs(root)
	dest, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	// Resolve existing ancestors so a symlink output parent cannot bypass this.
	suffix := []string{}
	ancestor := dest
	for {
		real, e := filepath.EvalSymlinks(ancestor)
		if e == nil {
			dest = real
			for i := len(suffix) - 1; i >= 0; i-- {
				dest = filepath.Join(dest, suffix[i])
			}
			break
		}
		if !os.IsNotExist(e) {
			return e
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return e
		}
		suffix = append(suffix, filepath.Base(ancestor))
		ancestor = parent
	}
	contexts := map[string]string{}
	if s.App.Build != nil {
		contexts["app"] = s.App.Build.Context
	}
	if s.Agent != nil && s.Agent.Build != nil {
		contexts["agent"] = s.Agent.Build.Context
	}
	for who, c := range contexts {
		contextPath, err := filepath.EvalSymlinks(filepath.Join(root, c))
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(contextPath, dest)
		if err != nil {
			return err
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return fmt.Errorf("output directory must be outside the %s build context: private incident/check artifacts must never enter a build image; set --out elsewhere", who)
		}
	}
	return nil
}
