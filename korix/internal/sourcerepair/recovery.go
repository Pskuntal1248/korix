package sourcerepair

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Recovery is read-only evidence about a retained local candidate. It is never
// permission to resume a model, redeploy, discard source or reinterpret a grade.
type Recovery struct {
	JournalVerified               bool   `json:"journal_verified"`
	CandidatePresent              bool   `json:"candidate_present"`
	CandidateVerified             bool   `json:"candidate_verified"`
	ImmutableInputsPassed         bool   `json:"immutable_inputs_passed"`
	Pending                       string `json:"pending,omitempty"`
	LastStage                     string `json:"last_stage,omitempty"`
	Deployments                   int    `json:"deployments"`
	StagingDirectories            int    `json:"staging_directories"`
	State                         string `json:"state"`
	ResumeAllowed                 bool   `json:"resume_allowed"`
	RuntimeReconciliationRequired bool   `json:"runtime_reconciliation_required"`
}

func InspectRecovery(dir string, p Plan, events []Event) (Recovery, error) {
	out := Recovery{State: "not_started"}
	if p.SHA256 == "" || len(p.Files) < 2 {
		return out, errors.New("recorded source plan missing")
	}

	entries, e := os.ReadDir(dir)
	if e != nil {
		return out, e
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".source-stage-") {
			out.StagingDirectories++
		}
	}
	// State machine refuses missing receipts, reorder, sequence gaps and unknown
	// events. A known unfinished operation remains a classified uncertain state.
	state := ""
	seq := 0
	lastDigest := ""
	buildDigest := ""
	builtImage := ""
	for _, v := range events {
		out.LastStage = v.Stage
		switch v.Stage {
		case "snapshot":
			if state != "" || v.Sequence != 0 || v.SourceSHA256 != p.SHA256 {
				return out, errors.New("invalid source snapshot receipt")
			}
			state = "ready"
			lastDigest = v.SourceSHA256
		case "edit_intent":
			if state != "ready" || v.Sequence != seq {
				return out, errors.New("invalid source edit intent")
			}
			state = "editing"
		case "edited":
			if state != "editing" || v.Sequence != seq || len(v.SourceSHA256) != 64 {
				return out, errors.New("invalid source edit receipt")
			}
			state = "ready"
			lastDigest = v.SourceSHA256
		case "fault_build_intent", "repair_build_intent":
			if state != "ready" || v.Sequence != seq+1 || v.Sequence > 4 || v.SourceSHA256 != lastDigest {
				return out, errors.New("invalid source build intent")
			}
			seq = v.Sequence
			buildDigest = v.SourceSHA256
			state = v.Stage
		case "fault_build_aborted", "repair_build_aborted":
			prefix := strings.TrimSuffix(v.Stage, "build_aborted")
			if (state != prefix+"build_intent" && state != prefix+"built") || v.Sequence != seq || v.SourceSHA256 != buildDigest {
				return out, errors.New("invalid source build abort receipt")
			}
			state = "ready"
		case "fault_built", "repair_built":
			if state != strings.TrimSuffix(v.Stage, "built")+"build_intent" || v.Sequence != seq || v.SourceSHA256 != buildDigest || !validImage(v.ImageID) {
				return out, errors.New("invalid source build receipt")
			}
			state = v.Stage
			builtImage = v.ImageID
		case "fault_deploy_intent", "repair_deploy_intent":
			if state != strings.TrimSuffix(v.Stage, "deploy_intent")+"built" || v.Sequence != seq || v.SourceSHA256 != buildDigest || v.ImageID != builtImage {
				return out, errors.New("invalid source deployment intent")
			}
			state = v.Stage
		case "fault_deployed", "repair_deployed":
			if state != strings.TrimSuffix(v.Stage, "deployed")+"deploy_intent" || v.Sequence != seq || v.SourceSHA256 != buildDigest || v.ImageID != builtImage {
				return out, errors.New("invalid source deployment receipt")
			}
			state = "ready"
			out.Deployments++
		default:
			return out, errors.New("unknown source recovery event")
		}
	}
	out.JournalVerified = true
	if state != "ready" && state != "" {
		out.Pending = state
		out.State = "interrupted_operation"
		out.RuntimeReconciliationRequired = true
	} else if state == "ready" {
		out.State = "recorded_candidate"
		out.RuntimeReconciliationRequired = true
	}
	candidate := filepath.Join(dir, "source-candidate")
	st, e := os.Lstat(candidate)
	if os.IsNotExist(e) {
		if len(events) > 0 {
			out.State = "candidate_missing"
		}
		if out.StagingDirectories > 0 && len(events) == 0 {
			out.State = "interrupted_snapshot"
		}
		return out, nil
	}
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return out, errors.New("unsafe retained source candidate")
	}
	out.CandidatePresent = true
	current, e := verifyCandidate(candidate, p, false)
	if e != nil {
		return out, e
	}
	out.ImmutableInputsPassed = true
	for _, original := range p.Files {
		if p.Allows(original.Path) {
			continue
		}
		found := false
		for _, now := range current.Files {
			if now.Path == original.Path && now.SHA256 == original.SHA256 {
				found = true
			}
		}
		if !found {
			out.ImmutableInputsPassed = false
		}
	}
	out.CandidateVerified = out.ImmutableInputsPassed && current.SHA256 == lastDigest
	if !out.ImmutableInputsPassed {
		out.State = "immutable_input_changed"
	} else if !out.CandidateVerified && out.Pending == "" {
		out.State = "candidate_changed_without_receipt"
	}
	return out, nil
}
func validImage(s string) bool {
	return len(s) == 71 && strings.HasPrefix(s, "sha256:") && strings.Trim(strings.TrimPrefix(s, "sha256:"), "0123456789abcdef") == ""
}
