package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

func (b *Backend) VerifySeededData(ctx context.Context) (*dataseed.Verification, error) {
	if b.dataPlan == nil {
		return nil, nil
	}
	p := b.dataPlan
	t := dataseed.Target{Service: p.Config.Service, RunID: b.RunID, Volume: "korix-" + b.RunID + "-" + p.Config.Volume, Mount: p.Mount, Database: p.Config.Database}
	out, e := b.Exec(ctx, "volume", "inspect", t.Volume)
	if e != nil {
		return nil, errors.New("verification volume unavailable")
	}
	var vols []struct {
		Name   string
		Labels map[string]string
	}
	if json.Unmarshal([]byte(out), &vols) != nil || len(vols) != 1 || vols[0].Name != t.Volume || vols[0].Labels[dockercli.LabelRun] != b.RunID || vols[0].Labels[dockercli.LabelManaged] != "true" {
		return nil, errors.New("verification volume ownership mismatch")
	}
	v, e := dataseed.VerifyPolicy(ctx, t, p.Prepared, p.Config.VerificationPolicy, func(c context.Context, argv ...string) (string, error) {
		name := "korix-data-check-" + b.RunID
		args, e := dockercli.RunArgs(dockercli.RunSpec{Name: name, Image: "python:3.12-alpine", Labels: dockercli.Labels(b.RunID, "data-oracle"), Network: "none", ReadOnly: true, MemoryMB: 128, CPUs: "0.5", PIDs: 32, Volumes: []dockercli.VolumeMount{{Name: t.Volume, Target: t.Mount, ReadOnly: true, NoCopy: true}}, Command: argv})
		if e != nil {
			return "", e
		}
		args = append(args[:1], args[2:]...)
		args = append(args[:1], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}, args[1:]...)...)
		result, runErr := b.Exec(c, args...)
		id, identityErr := dockercli.ContainerImage(c, b.Exec, name)
		if identityErr == nil {
			b.Images = append(b.Images, dockercli.ImageIdentity{Role: "data-oracle", Service: t.Service, Requested: "python:3.12-alpine", LocalID: id})
		}
		_, removeErr := b.Exec(c, "rm", "-f", name)
		if runErr != nil || identityErr != nil || removeErr != nil {
			return "", errors.New("direct database helper execution/identity/cleanup unavailable")
		}
		return result, nil
	})
	return &v, e
}
