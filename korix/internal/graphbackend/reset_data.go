package graphbackend

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

// ReadResetLogicalData is a controller-private logical SQLite fixture check.
// It is not ReadResetData: it cannot attest every byte/configuration in a volume,
// PostgreSQL state, arbitrary writable mounts or active workload state.
func (b *Backend) ReadResetLogicalData(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.Exec == nil || b.primary == nil {
		return nil, errors.New("reset data unavailable before setup")
	}
	if b.postgresPlan != nil || b.ackStarted || b.freshStarted || b.recoveryLost || b.lockHolder != nil {
		return nil, errors.New("logical reset readback does not cover current stateful workload")
	}
	if b.dataPlan == nil {
		return nil, errors.New("explicit reset data fixture required")
	}
	p := b.dataPlan
	t := dataseed.Target{Service: p.Config.Service, RunID: b.RunID, Volume: "korix-" + b.RunID + "-" + p.Config.Volume, Mount: p.Mount, Database: p.Config.Database}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	out, err := b.Exec(ctx, "volume", "inspect", t.Volume)
	var volumes []struct {
		Name   string
		Labels map[string]string
	}
	if err != nil || len(out) > 8192 || json.Unmarshal([]byte(out), &volumes) != nil || len(volumes) != 1 || volumes[0].Name != t.Volume || volumes[0].Labels[dockercli.LabelRun] != b.RunID || volumes[0].Labels[dockercli.LabelManaged] != "true" {
		return nil, errors.New("reset data volume ownership unavailable")
	}
	digest, err := dataseed.VerifyReset(ctx, t, p.Prepared, func(c context.Context, argv ...string) (string, error) {
		// Pin the helper before starting; unlike ordinary seed this path will not
		// resolve a mutable helper tag during a reset verification.
		if b.helperImageID == "" || b.helperEvidenceError != nil {
			return "", errors.New("reset helper identity required")
		}
		image, err := dockercli.ImageID(c, b.Exec, b.helperImageID)
		if err != nil || image != b.helperImageID {
			return "", errors.New("reset helper image unavailable")
		}
		name := "korix-reset-data-" + b.RunID
		args, err := dockercli.RunArgs(dockercli.RunSpec{Name: name, Image: image, Labels: dockercli.Labels(b.RunID, "reset-data-oracle"), Network: "none", ReadOnly: true, MemoryMB: 128, CPUs: "0.5", PIDs: 32, Volumes: []dockercli.VolumeMount{{Name: t.Volume, Target: t.Mount, ReadOnly: true, NoCopy: true}}, Command: argv})
		if err != nil {
			return "", err
		}
		args = append(args[:1], args[2:]...)
		args = append(args[:1], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}, args[1:]...)...)
		result, runErr := b.Exec(c, args...)
		identityErr := b.observeFixedHelper(c, name, "reset-data-oracle", t.Service)
		_, removeErr := b.Exec(c, "rm", "-f", name)
		if runErr != nil || identityErr != nil || removeErr != nil {
			return "", errors.New("reset data helper execution/identity/cleanup unavailable")
		}
		return result, nil
	})
	if err != nil {
		return nil, err
	}
	if digest != p.FixtureSHA256 {
		return nil, errors.New("reset fixture identity mismatch")
	}
	return map[string]string{p.Config.Service: digest}, nil
}
