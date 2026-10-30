package experiment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
)

// PolicyDigest commits exact private operator policy bytes. It is separate from
// project selection: policy/evidence never becomes app/agent build-context data.
func PolicyDigest(raw []byte) (string, error) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return "", errors.New("bounded explicit operator policy required")
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:]), nil
}

// MaterializeAttemptSource creates a new private source root from the immutable
// selected project. It validates policy/scenario before writing and checks the
// selected source again after copying. This prepares build inputs only; the
// caller must still pin actual images and independently verify all reset data.
// It never deletes/reuses a prior destination or changes the original project.
func (r ResetContract) MaterializeAttemptSource(ctx context.Context, project, destination string, s *scenario.Scenario, policy []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.VerifyScenario(s); err != nil {
		return err
	}
	digest, err := PolicyDigest(policy)
	if err != nil {
		return err
	}
	if digest != r.PolicySHA256 {
		return errors.New("reset operator policy changed")
	}
	if err = r.VerifyProject(ctx, project); err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(project)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(destination))
	if err != nil {
		return err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return err
	}
	target := filepath.Join(parent, filepath.Base(destination))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return errors.New("private attempt source must be outside original project")
	}
	if _, err = os.Lstat(target); !os.IsNotExist(err) {
		return errors.New("attempt source destination exists or cannot be verified")
	}
	if err = sourceprep.MaterializeProject(ctx, root, target, r.Project); err != nil {
		return err
	}
	return r.VerifyProject(ctx, target)
}
