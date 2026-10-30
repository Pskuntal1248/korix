package experiment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/Pskuntal1248/korix/internal/sourceprep"
)

// ResetContract describes the immutable inputs used for every attempt. It is
// controller-private: never pass source hashes, fault identities or grading
// contracts to an agent. A source hash alone is insufficient because dependency
// resolution/build output can vary. The exact locally resolved image IDs for
// app and agent must also match; every stateful data fixture needs a digest.
// This declaration is not runtime verification by itself.
type ResetContract struct {
	Project        sourceprep.ProjectPlan `json:"project"`
	Images         map[string]string      `json:"images"`
	Data           map[string]string      `json:"data"`
	Topology       map[string]string      `json:"topology,omitempty"`
	Configuration  map[string]string      `json:"configuration,omitempty"`
	ScenarioSHA256 string                 `json:"scenario_sha256"`
	PolicySHA256   string                 `json:"policy_sha256"`
}

var digestRE = regexp.MustCompile(`^[a-f0-9]{64}$`)
var imageDigestRE = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var serviceIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func (r ResetContract) Validate() error {
	if !digestRE.MatchString(r.Project.Digest) || len(r.Project.Files) == 0 || !digestRE.MatchString(r.ScenarioSHA256) || !digestRE.MatchString(r.PolicySHA256) || len(r.Images) < 2 || len(r.Images) > 65 {
		return errors.New("complete immutable reset contract required")
	}
	if _, ok := r.Images["agent"]; !ok {
		return errors.New("agent image identity required")
	}
	for service, image := range r.Images {
		if !serviceIDRE.MatchString(service) || !imageDigestRE.MatchString(image) {
			return errors.New("exact image IDs required; tags are not reset identities")
		}
	}
	for service, digest := range r.Topology {
		if !serviceIDRE.MatchString(service) || !digestRE.MatchString(digest) {
			return errors.New("exact private topology digests required")
		}
	}
	for service, digest := range r.Configuration {
		if !serviceIDRE.MatchString(service) || !digestRE.MatchString(digest) {
			return errors.New("exact private configuration digests required")
		}
	}
	for service, digest := range r.Data {
		if !serviceIDRE.MatchString(service) || !digestRE.MatchString(digest) {
			return errors.New("exact data fixture digests required")
		}
	}
	return nil
}

// VerifyProject checks selected source bytes, root and no unexpected files.
// Runtime image/data readback still belongs to the backend after setup.
func (r ResetContract) VerifyProject(ctx context.Context, root string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := r.Validate(); e != nil {
		return e
	}
	return sourceprep.VerifyProjectContext(ctx, root, r.Project)
}

// VerifyRuntime compares independent controller readback, not agent claims.
// Missing or extra images/data also refuse: partial reset is not equivalent.
func (r ResetContract) VerifyRuntime(images, data map[string]string) error {
	if len(r.Configuration) != 0 || len(r.Topology) != 0 {
		return errors.New("reset configuration readback required; use complete runtime verification")
	}
	return r.VerifyRuntimeComplete(images, data, nil, nil)
}

// VerifyRuntimeWithConfiguration compares explicit independent readbacks for
// all declared maps. This still cannot establish unrepresented reset state.
func (r ResetContract) VerifyRuntimeWithConfiguration(images, data, configuration map[string]string) error {
	if len(r.Topology) != 0 {
		return errors.New("reset topology readback required; use complete runtime verification")
	}
	return r.VerifyRuntimeComplete(images, data, configuration, nil)
}

// VerifyRuntimeComplete compares every declared identity map. Other reset
// dimensions not represented by this contract still require separate proof.
func (r ResetContract) VerifyRuntimeComplete(images, data, configuration, topology map[string]string) error {
	if e := r.Validate(); e != nil {
		return e
	}
	same := func(a, b map[string]string) bool {
		if len(a) != len(b) {
			return false
		}
		for k, v := range a {
			if b[k] != v {
				return false
			}
		}
		return true
	}
	if !same(r.Images, images) || !same(r.Data, data) || !same(r.Configuration, configuration) || !same(r.Topology, topology) {
		return errors.New("reset runtime identity mismatch")
	}
	return nil
}

// ResetImageReader must read the runtime through a controller-owned backend,
// rather than return its earlier report inventory. Data readback is deliberately
// not folded into image verification: a successful image check alone must never
// open the retry release gate.
type ResetImageReader interface {
	ReadResetImages(context.Context) (map[string]string, error)
}

func (r ResetContract) VerifyBackendImages(ctx context.Context, backend ResetImageReader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.Validate(); err != nil {
		return err
	}
	if backend == nil {
		return errors.New("independent backend image readback required")
	}
	actual, err := backend.ReadResetImages(ctx)
	if err != nil {
		return err
	}
	if len(actual) != len(r.Images) {
		return errors.New("reset image inventory mismatch")
	}
	for k, want := range r.Images {
		if actual[k] != want {
			return errors.New("reset image identity mismatch")
		}
	}
	return nil
}

// Digest commits the complete validated reset declaration. It is private
// controller evidence, never a prompt or a statement that reset was performed.
func (r ResetContract) Digest() (string, error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:]), nil
}

// ResetConfigurationReader reads startup settings from actual runtime
// containers, not the original launch arguments. Coverage remains deliberately
// separate from images and data so partial evidence never opens the retry gate.
type ResetConfigurationReader interface {
	ReadResetConfiguration(context.Context) (map[string]string, error)
}

func (r ResetContract) VerifyBackendConfiguration(ctx context.Context, backend ResetConfigurationReader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.Validate(); err != nil {
		return err
	}
	if backend == nil || len(r.Configuration) == 0 {
		return errors.New("explicit private reset configuration contract required")
	}
	actual, err := backend.ReadResetConfiguration(ctx)
	if err != nil {
		return err
	}
	if len(actual) != len(r.Configuration) {
		return errors.New("reset configuration inventory mismatch")
	}
	for key, want := range r.Configuration {
		if actual[key] != want {
			return errors.New("reset configuration identity mismatch")
		}
	}
	return nil
}

// ResetTopologyReader returns actual selected resource/topology identities.
// It cannot establish unrepresented network policy or stateful data contents.
type ResetTopologyReader interface {
	ReadResetTopology(context.Context) (map[string]string, error)
}

func (r ResetContract) VerifyBackendTopology(ctx context.Context, backend ResetTopologyReader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.Validate(); err != nil {
		return err
	}
	if backend == nil || len(r.Topology) == 0 {
		return errors.New("explicit private reset topology contract required")
	}
	actual, err := backend.ReadResetTopology(ctx)
	if err != nil {
		return err
	}
	if len(actual) != len(r.Topology) {
		return errors.New("reset topology inventory mismatch")
	}
	for key, want := range r.Topology {
		if actual[key] != want {
			return errors.New("reset topology identity mismatch")
		}
	}
	return nil
}
