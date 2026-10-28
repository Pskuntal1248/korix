package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strings"
)

// seedData uses a fixed controller helper before any service begins. No app
// code, controller paths, SQL, host mounts or external network go into helper.
func (b *Backend) seedData(ctx context.Context, p dataseed.Plan) (dataseed.Evidence, error) {
	target := dataseed.Target{Service: p.Config.Service, RunID: b.RunID, Volume: "korix-" + b.RunID + "-" + p.Config.Volume, Mount: p.Mount, Database: p.Config.Database}
	evidence := dataseed.Evidence{FixtureSHA256: p.FixtureSHA256, Rows: p.Rows}
	if e := target.Validate(); e != nil {
		return evidence, e
	}
	// Docker volume create can return an old existing name. Require current
	// labels and no existing containers using it before asserting fresh state.
	out, e := b.Exec(ctx, "volume", "inspect", target.Volume)
	if e != nil {
		return evidence, errors.New("seed volume ownership unavailable")
	}
	var vols []struct {
		Name   string
		Labels map[string]string
	}
	if json.Unmarshal([]byte(out), &vols) != nil || len(vols) != 1 || vols[0].Name != target.Volume || vols[0].Labels[dockercli.LabelRun] != b.RunID || vols[0].Labels[dockercli.LabelManaged] != "true" {
		return evidence, errors.New("seed volume ownership mismatch")
	}
	attached, e := b.Exec(ctx, "ps", "-aq", "--filter", "volume="+target.Volume)
	if e != nil || strings.TrimSpace(attached) != "" {
		return evidence, errors.New("seed volume already attached or unverifiable")
	}
	return dataseed.Apply(ctx, target, p.Prepared, func(c context.Context, argv ...string) (string, error) {
		args, e := dockercli.RunArgs(dockercli.RunSpec{Name: "korix-seed-" + b.RunID, Image: "python:3.12-alpine", Labels: dockercli.Labels(b.RunID, "data-seed"), Network: "none", ReadOnly: true, MemoryMB: 128, CPUs: "0.5", PIDs: 32, Volumes: []dockercli.VolumeMount{{Name: target.Volume, Target: target.Mount, NoCopy: true}}, Command: argv})
		if e != nil {
			return "", e
		}
		args = append(args[:1], args[2:]...)
		args = append(args[:1], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}, args[1:]...)...)

		name := "korix-seed-" + b.RunID
		out, runErr := b.Exec(c, args...)
		// The short-lived helper must remain inspectable after it exits.
		// Global label-scoped teardown still owns cleanup on every failure.
		imageID, identityErr := dockercli.ContainerImage(c, b.Exec, name)
		if identityErr == nil {
			b.Images = append(b.Images, dockercli.ImageIdentity{Role: "data-seed", Service: target.Service, Requested: "python:3.12-alpine", LocalID: imageID})
		}
		_, removeErr := b.Exec(c, "rm", "-f", name)
		if runErr != nil || identityErr != nil || removeErr != nil {
			return "", fmt.Errorf("fixed SQLite seed helper execution/identity/cleanup not confirmed")
		}
		return out, nil
	})
}
