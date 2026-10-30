// Package repoinfer inspects a user-supplied repository and proposes an
// explicit, evidence-backed runnable setup: base image, install and start
// argv, port, readiness, source files, writable paths, data hints and
// compatible fault types. It never executes source, build or package
// scripts. Every choice carries the exact evidence it was derived from;
// anything unresolved becomes an explicit question instead of a guess.
// A proposal is preparation input only: it grants no runtime privileges,
// and the generated setup is not validated until the confirmed source
// snapshot has been built, started and baselined on real Docker.
package repoinfer

import (
	"context"
	"errors"
	"sort"
)

const Version = "korix/repo-inference-v1alpha1"

// Choice is one proposed value plus the evidence it was read from. Certain is
// false when the value is a framework default or weak inference the owner
// should confirm rather than a fact read from the repository.
type Choice struct {
	Value    string   `json:"value"`
	Evidence []string `json:"evidence"`
	Certain  bool     `json:"certain"`
}

// Question is a single unresolved decision the owner must answer. Blocking
// questions mean the proposal cannot produce a runnable setup without an
// answer; non-blocking questions confirm an inferred default.
type Question struct {
	ID       string   `json:"id"`
	Ask      string   `json:"ask"`
	Options  []string `json:"options,omitempty"`
	Blocking bool     `json:"blocking"`
}

// DataHints names discovered schema, migration, database and fixture inputs.
// Discovery is metadata only; it does not prove the data loads or is current.
type DataHints struct {
	SchemaPaths   []string `json:"schema_paths,omitempty"`
	MigrationDirs []string `json:"migration_dirs,omitempty"`
	SQLiteFiles   []string `json:"sqlite_files,omitempty"`
	SeedScripts   []string `json:"seed_scripts,omitempty"`
	PostgresDeps  []string `json:"postgres_deps,omitempty"`
}

// Warning is a safety finding from inspecting an existing Dockerfile.
// Blocking warnings must be resolved before the file is trusted for a
// build; a Dockerfile's presence never makes it trusted.
type Warning struct {
	Issue    string `json:"issue"`
	Evidence string `json:"evidence"`
	Blocking bool   `json:"blocking"`
}

// FaultTrait is one executable fault type that discovered app traits make
// applicable, with the traits as evidence. Applicability is not proof the
// fault manifests; the admitted baseline and expected check establish that.
type FaultTrait struct {
	Fault    string   `json:"fault"`
	Evidence []string `json:"evidence"`
}

// Proposal is the complete inference result. Ready is false while any
// blocking question is unanswered. Files is the proposed bounded source
// snapshot; it follows the same exclusion rules as source preparation.
type Proposal struct {
	APIVersion string `json:"api_version"`
	// Stack is the detected runtime family: dockerfile, python-flask,
	// python-django, python-fastapi, python, node, go, or empty when no
	// supported stack was detected.
	Stack            string     `json:"stack"`
	BaseImage        *Choice    `json:"base_image,omitempty"`
	Install          [][]string `json:"install,omitempty"`
	InstallEvidence  []string   `json:"install_evidence,omitempty"`
	Command          []string   `json:"command,omitempty"`
	CommandEvidence  []string   `json:"command_evidence,omitempty"`
	Port             *Choice    `json:"port,omitempty"`
	ReadinessPath    *Choice    `json:"readiness_path,omitempty"`
	WritablePaths    []string   `json:"writable_paths,omitempty"`
	WritableEvidence []string   `json:"writable_evidence,omitempty"`
	// ExistingDockerfile names a repository Dockerfile the proposal reuses
	// after inspection. When set, BaseImage/Install/Command describe the
	// inspected contents and generation is unnecessary.
	ExistingDockerfile string       `json:"existing_dockerfile,omitempty"`
	Warnings           []Warning    `json:"warnings,omitempty"`
	Files              []string     `json:"files"`
	Data               DataHints    `json:"data"`
	CompatibleFaults   []FaultTrait `json:"compatible_faults,omitempty"`
	Questions          []Question   `json:"questions,omitempty"`
	Ready              bool         `json:"ready"`
	Limits             []string     `json:"limits"`
}

func limits() []string {
	return []string{
		"inference reads repository metadata and bounded source text only; it never executes source, build, package or interpreter commands",
		"every choice lists its evidence; inferred defaults are marked not certain and need owner confirmation",
		"a ready proposal is not a validated setup: the app is proven only by building, starting, readiness and a real business operation on Docker",
		"discovered schema/data paths are hints; loading and correctness are verified separately",
		"compatible fault types come from static traits; manifestation and expected checks are established by the admitted baseline, not inference",
	}
}

type scan struct {
	files       []string // regular files, slash-separated, bounded
	content     map[string][]byte
	truncated   []string
	entryBudget int
	byteBudget  int64
	totalBytes  int64
}

// Propose inspects the repository at root and returns the evidence-backed
// proposal. A non-nil error means the repository could not be scanned at
// all; unresolved choices are reported in Questions instead.
func Propose(ctx context.Context, root string) (Proposal, error) {
	p, _, err := proposeWithScan(ctx, root)
	return p, err
}

// proposeWithScan is Propose that also returns the bounded scan, so
// candidate derivation reuses exactly the same evidence.
func proposeWithScan(ctx context.Context, root string) (Proposal, *scan, error) {
	p := Proposal{APIVersion: Version, Limits: limits()}
	if ctx == nil {
		return p, nil, errors.New("context required")
	}
	s, err := scanRepo(ctx, root)
	if err != nil {
		return p, nil, err
	}
	p.Files = s.files
	p.Data = dataHints(s)
	applyDockerfile(s, &p)
	if p.Stack == "" {
		applyPython(s, &p)
	}
	if p.Stack == "" {
		applyNode(s, &p)
	}
	if p.Stack == "" {
		applyGo(s, &p)
	}
	if p.Stack == "" {
		p.Questions = append(p.Questions, Question{
			ID: "stack", Blocking: true,
			Ask: "No supported stack detected (expected a Dockerfile, Python, Node.js or Go project). Which runtime should Korix use, or should onboarding stop here?",
		})
	}
	p.CompatibleFaults = faultTraits(s, &p)
	p.Ready = true
	for _, q := range p.Questions {
		if q.Blocking {
			p.Ready = false
		}
	}
	for _, w := range p.Warnings {
		if w.Blocking {
			p.Ready = false
		}
	}
	sort.Strings(p.Files)
	return p, s, nil
}

func addQ(p *Proposal, id, ask string, blocking bool, options ...string) {
	p.Questions = append(p.Questions, Question{ID: id, Ask: ask, Blocking: blocking, Options: options})
}
