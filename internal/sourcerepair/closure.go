package sourcerepair

import (
	"errors"
	"os"
	"path/filepath"
)

// VerifyCandidate permits edited selected source, but nothing outside the
// admitted file closure and no changed immutable build/module inputs.
func VerifyCandidate(dir string, original Plan) (Plan, error) {
	return verifyCandidate(dir, original, true)
}
func verifyCandidate(dir string, original Plan, immutable bool) (Plan, error) {
	var empty Plan
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return empty, errors.New("candidate root excluded")
	}
	allowed := map[string]bool{}
	for _, f := range original.Files {
		allowed[f.Path] = true
	}
	count, visited := 0, 0
	e = filepath.WalkDir(dir, func(name string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		visited++
		if visited > 1024 || d.Type()&os.ModeSymlink != 0 {
			return errors.New("candidate traversal bound or symlink")
		}
		if d.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(dir, name)
		if e != nil {
			return e
		}
		if !allowed[filepath.ToSlash(rel)] {
			return errors.New("unexpected source candidate input")
		}
		count++
		return nil
	})
	if e != nil {
		return empty, e
	}
	if count != len(allowed) {
		return empty, errors.New("candidate input missing")
	}
	now, e := Prepare(dir, original.Config)
	if e != nil {
		return empty, e
	}
	for _, f := range original.Files {
		if !immutable || original.Allows(f.Path) {
			continue
		}
		found := false
		for _, v := range now.Files {
			if v.Path == f.Path && v.SHA256 == f.SHA256 {
				found = true
			}
		}
		if !found {
			return empty, errors.New("immutable source candidate input changed")
		}
	}
	return now, nil
}
