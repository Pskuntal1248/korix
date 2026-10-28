package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockercli"
)

func (b *Backend) VerifySeededData(ctx context.Context) (*dataseed.Verification, error) {
	if b.lockErr != nil {
		return nil, b.lockErr
	}
	if b.postgresPlan != nil {
		if b.lockHolder != nil && !b.lockReleased {
			if _, e := b.lockContract.Inspect(ctx, b.postgresPlan.Prepared, b.postgresSQL); e != nil {
				return nil, e
			}
			return nil, errors.New("full direct rows unavailable while confirmed lock remains")
		}
		return b.verifyPostgres(ctx)
	}
	return b.verifyData(ctx, "", false)
}
func (b *Backend) VerifyFaultSeededData(ctx context.Context) (*dataseed.Verification, error) {
	if b.lockHolder != nil && !b.lockReleased {
		return b.verifyLockedFaultData(ctx)
	}
	if b.recoveryLost && b.recoveryPlan != nil {
		if _, e := b.recoveryOperation(ctx, "missing"); e != nil {
			return nil, e
		}
		return b.verifyData(ctx, b.recoveryPlan.Config.Table, false)
	}
	return b.VerifySeededData(ctx)
}
func (b *Backend) verifyData(ctx context.Context, absent string, absentRows bool) (*dataseed.Verification, error) {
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
	executor := func(c context.Context, argv ...string) (string, error) {
		name := "korix-data-check-" + b.RunID
		if absentRows {
			argv = append(argv, "absent-rows")
		}
		image, e := b.fixedHelperImage()
		if e != nil {
			return "", e
		}
		args, e := dockercli.RunArgs(dockercli.RunSpec{Name: name, Image: image, Labels: dockercli.Labels(b.RunID, "data-oracle"), Network: "none", ReadOnly: true, MemoryMB: 128, CPUs: "0.5", PIDs: 32, Volumes: []dockercli.VolumeMount{{Name: t.Volume, Target: t.Mount, ReadOnly: true, NoCopy: true}}, Command: argv})
		if e != nil {
			return "", e
		}
		args = append(args[:1], args[2:]...)
		args = append(args[:1], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}, args[1:]...)...)
		result, runErr := b.Exec(c, args...)
		identityErr := b.observeFixedHelper(c, name, "data-oracle", t.Service)
		_, removeErr := b.Exec(c, "rm", "-f", name)
		if runErr != nil || identityErr != nil || removeErr != nil {
			return "", errors.New("direct database helper execution/identity/cleanup unavailable")
		}
		return result, nil
	}
	var v dataseed.Verification
	if absent != "" {
		v, e = dataseed.VerifyAbsentTable(ctx, t, p.Prepared, p.Config.VerificationPolicy, absent, executor)
	} else {
		v, e = dataseed.VerifyPolicy(ctx, t, p.Prepared, p.Config.VerificationPolicy, executor)
	}
	return &v, e
}

func (b *Backend) replayAbsence(c context.Context) (*dataseed.Verification, error) {
	original := b.dataPlan.Prepared
	b.dataPlan.Prepared = b.ackPlan.Prepared
	defer func() { b.dataPlan.Prepared = original }()
	v, e := b.verifyData(c, "", true)
	if e != nil || v == nil || !v.Passed {
		return nil, errors.New("replay requires all acknowledged identities absent; no partial retry")
	}
	return v, nil
}
