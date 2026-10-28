package dockerbackend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"os"
	"path/filepath"
	"strings"
)

func (b *Backend) ConfigureSource(p sourcerepair.Plan, dir string, sink func(sourcerepair.Event) error) error {
	if sink == nil || p.SHA256 == "" {
		return errors.New("source evidence sink required")
	}
	b.sourcePlan = &p
	b.sourceDir = dir
	b.sourceSink = sink
	return nil
}
func (b *Backend) prepareSource(c context.Context, s *scenario.Scenario) error {
	if s.App.Source == nil {
		return nil
	}
	if b.sourcePlan == nil || b.sourceDir == "" {
		return errors.New("source repair unconfigured")
	}
	origin := filepath.Join(b.ProjectDir, s.App.Build.Context)
	if e := sourcerepair.Materialize(c, origin, b.sourceDir, *b.sourcePlan); e != nil {
		return e
	}
	s.App.Build = &scenario.Build{Context: b.sourceDir, Port: s.App.Build.Port}
	e := b.sourceSink(sourcerepair.Event{Stage: "snapshot", SourceSHA256: b.sourcePlan.SHA256})
	if e != nil {
		b.sourceErr = e
		return e
	}
	b.sourceSnapshot = true
	return nil
}
func (b *Backend) ReadSource(c context.Context, name string) (string, error) {
	if b.sourcePlan == nil || !b.sourcePlan.Allows(name) {
		return "", errors.New("source outside editable scope")
	}
	if b.sourceErr != nil {
		return "", errors.New("source candidate evidence unavailable")
	}
	if _, e := sourcerepair.VerifyCandidate(b.sourceDir, *b.sourcePlan); e != nil {
		b.sourceErr = e
		return "", e
	}
	raw, e := sourcerepair.Read(b.sourceDir, name)
	return string(raw), e
}
func (b *Backend) WriteSource(c context.Context, name, content string) (string, error) {
	if b.sourcePlan == nil || !b.sourcePlan.Allows(name) || len(content) > 65536 || strings.ContainsRune(content, 0) || b.sourceErr != nil {
		return "", errors.New("source write unavailable or outside scope")
	}
	if e := c.Err(); e != nil {
		return "", e
	}
	target := filepath.Join(b.sourceDir, filepath.FromSlash(name))
	if _, e := sourcerepair.Read(b.sourceDir, name); e != nil {
		return "", e
	}
	if _, e := sourcerepair.VerifyCandidate(b.sourceDir, *b.sourcePlan); e != nil {
		b.sourceErr = e
		return "", e
	}
	if e := b.sourceSink(sourcerepair.Event{Stage: "edit_intent", Sequence: b.sourceSequence}); e != nil {
		b.sourceErr = e
		return "", e
	}
	f, e := os.CreateTemp(filepath.Dir(target), ".candidate-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.WriteString(content)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		e = os.Rename(f.Name(), target)
	}
	if e == nil {
		d, err := os.Open(filepath.Dir(target))
		if err == nil {
			err = d.Sync()
			d.Close()
		}
		e = err
	}
	if e != nil {
		b.sourceErr = e
		return "", e
	}
	plan, e := sourcerepair.VerifyCandidate(b.sourceDir, *b.sourcePlan)
	if e == nil {
		e = b.sourceSink(sourcerepair.Event{Stage: "edited", Sequence: b.sourceSequence, SourceSHA256: plan.SHA256})
	}
	if e != nil {
		b.sourceErr = e
		return "", e
	}
	return "candidate source updated; running app unchanged until rebuild_app", nil
}
func (b *Backend) rebuildSource(c context.Context, stage string) (note string, err error) {
	deployed := false
	buildIntent := false
	var recoveryDigest string
	defer func() {
		if err != nil && buildIntent && !deployed && b.sourceErr == nil {
			if e := b.sourceSink(sourcerepair.Event{Stage: stage + "_build_aborted", Sequence: b.sourceSequence, SourceSHA256: recoveryDigest}); e != nil {
				b.sourceErr = e
				err = errors.Join(err, e)
			}
		}
		if deployed && err != nil {
			b.sourceErr = err
		}
	}()
	if b.sourcePlan == nil || b.name == "" || b.sourceErr != nil || b.sourceSequence >= 4 {
		return "", errors.New("source rebuild unavailable or four-candidate budget exhausted")
	}
	p, e := sourcerepair.VerifyCandidate(b.sourceDir, *b.sourcePlan)
	if e != nil {
		b.sourceErr = e
		return "", e
	}
	b.sourceSequence++
	image := "korix-source:" + b.RunID + "-" + string(rune('0'+b.sourceSequence))
	emit := func(phase, id string) error {
		e := b.sourceSink(sourcerepair.Event{Stage: phase, Sequence: b.sourceSequence, SourceSHA256: p.SHA256, ImageID: id})
		if e != nil {
			b.sourceErr = e
		}
		return e
	}
	if e = emit(stage+"_build_intent", ""); e != nil {
		return "", e
	}
	buildIntent = true
	recoveryDigest = p.SHA256
	args, e := dockercli.BuildArgs(b.RunID, image, b.sourceDir)
	if e != nil {
		return "", e
	}
	if _, e = b.Exec(c, args...); e != nil {
		return "", errors.New("candidate build failed; running app unchanged")
	}
	afterBuild, e := sourcerepair.VerifyCandidate(b.sourceDir, *b.sourcePlan)
	if e != nil || afterBuild.SHA256 != p.SHA256 {
		b.sourceErr = errors.New("candidate changed during build")
		return "", b.sourceErr
	}
	built, e := dockercli.ImageID(c, b.Exec, image)
	if e != nil {
		return "", e
	}
	if e = emit(stage+"_built", built); e != nil {
		return "", e
	}
	before, e := dockercli.InvariantSnapshot(c, b.Exec, b.name)
	if e != nil {
		return "", e
	}
	valid := before == b.invariantBaseline
	if b.sourceCurrentImage != "" {
		valid = sameRuntimeExceptImage(b.invariantBaseline, before, b.sourceCurrentImage)
	}
	if !valid {
		return "", errors.New("runtime changed before source deploy")
	}
	if e = emit(stage+"_deploy_intent", built); e != nil {
		return "", e
	}
	spec := b.cur
	spec.Image = built
	b.sourceDeploymentPending = true
	deployed = true
	_, e = b.recreate(c, spec)
	if e != nil {
		return "", e
	}
	actual, e := dockercli.ContainerImage(c, b.Exec, b.name)
	if e != nil || actual != built {
		return "", errors.New("candidate image execution unverified")
	}
	after, e := dockercli.InvariantSnapshot(c, b.Exec, b.name)
	if e != nil {
		return "", e
	}
	if !sameRuntimeExceptImage(before, after, built) {
		return "", errors.New("candidate changed runtime beyond image")
	}
	b.cur = spec
	b.sourceCurrentImage = built
	if e = emit(stage+"_deployed", built); e != nil {
		return "", e
	}
	b.sourceDeployments++
	b.sourceDeploymentPending = false
	b.Images = append(b.Images, dockercli.ImageIdentity{Role: "source-candidate", Requested: image, LocalID: built})
	return "candidate rebuilt and image confirmed; independent checks determine correctness", nil
}
func (b *Backend) RebuildApp(c context.Context) (string, error) { return b.rebuildSource(c, "repair") }
func sameRuntimeExceptImage(before, after, image string) bool {
	lines := strings.Split(before, "\n")
	var fields map[string]json.RawMessage
	if len(lines) == 0 || json.Unmarshal([]byte(lines[0]), &fields) != nil {
		return false
	}
	fields["image"], _ = json.Marshal(image)
	raw, _ := json.Marshal(fields)
	lines[0] = string(raw)
	return strings.Join(lines, "\n") == after
}
func (b *Backend) injectSource(c context.Context, f scenario.Fault) (runner.Injection, error) {
	v := runner.Injection{FaultID: f.ID}
	raw, e := sourcerepair.Read(b.ProjectDir, f.Params["patch"])
	if e != nil {
		return v, e
	}
	h := sha256.Sum256(raw)
	if b.sourceFaultSHA256 != "" && hex.EncodeToString(h[:]) != b.sourceFaultSHA256 {
		return v, errors.New("replacement fixture changed since admission")
	}
	before, e := b.ReadSource(c, f.Params["file"])
	if e != nil || before == string(raw) {
		return v, errors.New("source replacement must change declared file")
	}
	if _, e = b.WriteSource(c, f.Params["file"], string(raw)); e != nil {
		return v, e
	}
	if _, e = b.rebuildSource(c, "fault"); e != nil {
		return v, e
	}
	got, e := b.ReadSource(c, f.Params["file"])
	if e != nil || got != string(raw) {
		return v, errors.New("source replacement unconfirmed")
	}
	v.Applied = true
	v.Evidence = "declared source replacement candidate built and actual image confirmed; functional symptom graded separately"
	return v, nil
}

func (b *Backend) SourceRepairSummary() *sourcerepair.Summary {
	if b.sourcePlan == nil {
		return nil
	}
	return &sourcerepair.Summary{Configured: true, Snapshot: b.sourceSnapshot, Builds: b.sourceSequence, Deployments: b.sourceDeployments, LastDeploymentConfirmed: b.sourceDeployments > 0 && !b.sourceDeploymentPending, EvidenceFailed: b.sourceErr != nil}
}

func (b *Backend) PinSourceFault(sha string) { b.sourceFaultSHA256 = sha }
