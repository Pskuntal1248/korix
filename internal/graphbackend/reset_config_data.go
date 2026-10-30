package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ReadResetLogicalConfig verifies explicit nonsecret JSON values and no extra
// root-volume files through an owned readonly pinned helper. Not whole volume.
func (b *Backend) ReadResetLogicalConfig(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.Exec == nil || b.primary == nil || b.configPlan == nil || b.helperImageID == "" || b.helperEvidenceError != nil {
		return nil, errors.New("reset config unavailable before complete pinned setup")
	}
	p := b.configPlan
	volume := "korix-" + b.RunID + "-" + p.Config.Volume
	out, err := b.Exec(ctx, "volume", "inspect", volume)
	var volumes []struct {
		Name   string
		Labels map[string]string
	}
	if err != nil || len(out) > 8192 || json.Unmarshal([]byte(out), &volumes) != nil || len(volumes) != 1 || volumes[0].Name != volume || volumes[0].Labels[dockercli.LabelRun] != b.RunID || volumes[0].Labels[dockercli.LabelManaged] != "true" {
		return nil, errors.New("reset config volume ownership unavailable")
	}
	digest, err := configfile.VerifyReset(ctx, *p, func(c context.Context, argv ...string) (string, error) {
		image, err := dockercli.ImageID(c, b.Exec, b.helperImageID)
		if err != nil || image != b.helperImageID {
			return "", errors.New("reset config helper unavailable")
		}
		name := "korix-reset-config-" + b.RunID
		args, err := dockercli.RunArgs(dockercli.RunSpec{Name: name, Image: image, Labels: dockercli.Labels(b.RunID, "reset-config-oracle"), Network: "none", ReadOnly: true, MemoryMB: 64, CPUs: "0.25", PIDs: 16, Volumes: []dockercli.VolumeMount{{Name: volume, Target: p.Mount, ReadOnly: true, NoCopy: true}}, Command: argv})
		if err != nil {
			return "", err
		}
		args = append(args[:1], args[2:]...)
		args = append(args[:1], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}, args[1:]...)...)
		result, runErr := b.Exec(c, args...)
		identityErr := b.observeFixedHelper(c, name, "reset-config-oracle", p.Config.Service)
		_, removeErr := b.Exec(c, "rm", "-f", name)
		if runErr != nil || identityErr != nil || removeErr != nil {
			return "", errors.New("reset config helper execution/identity/cleanup unavailable")
		}
		return result, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{p.Config.Service: digest}, nil
}
