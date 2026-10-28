package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
)

func (b *Backend) recoveryOperation(c context.Context, op string) (string, error) {
	p := b.recoveryPlan
	if p == nil || b.dataPlan == nil {
		return "", errors.New("recovery declaration unavailable")
	}
	for _, volume := range []string{p.Data.Config.Volume, p.Config.Volume} {
		name := "korix-" + b.RunID + "-" + volume
		out, e := b.Exec(c, "volume", "inspect", name)
		var rows []struct {
			Name   string
			Labels map[string]string
		}
		if e != nil || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || rows[0].Name != name || rows[0].Labels[dockercli.LabelRun] != b.RunID || rows[0].Labels[dockercli.LabelManaged] != "true" {
			return "", errors.New("recovery volume ownership unavailable")
		}
	}
	return sqliterecovery.Run(c, *p, op, b.recoveryHash, func(c context.Context, argv ...string) (string, error) {
		name := "korix-recovery-" + b.RunID
		args, e := dockercli.RunArgs(dockercli.RunSpec{Name: name, Image: "python:3.12-alpine", Labels: dockercli.Labels(b.RunID, "sqlite-recovery"), Network: "none", ReadOnly: true, MemoryMB: 128, CPUs: "0.5", PIDs: 16, Volumes: []dockercli.VolumeMount{{Name: "korix-" + b.RunID + "-" + p.Data.Config.Volume, Target: p.Data.Mount, NoCopy: true, ReadOnly: op == "snapshot" || op == "missing" || op == "verify"}, {Name: "korix-" + b.RunID + "-" + p.Config.Volume, Target: p.Mount, NoCopy: true, ReadOnly: op != "snapshot"}}, Command: argv})
		if e != nil {
			return "", e
		}
		args = append(args[:1], args[2:]...)
		args = append(args[:1], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}, args[1:]...)...)
		out, runErr := b.Exec(c, args...)
		id, idErr := dockercli.ContainerImage(c, b.Exec, name)
		if idErr == nil {
			b.Images = append(b.Images, dockercli.ImageIdentity{Role: "sqlite-recovery", Service: p.Config.Service, Requested: "python:3.12-alpine", LocalID: id})
		}
		_, removeErr := b.Exec(c, "rm", "-f", name)
		if runErr != nil || idErr != nil || removeErr != nil {
			return "", errors.New("recovery helper execution/identity/cleanup unavailable")
		}
		return out, nil
	})
}
func (b *Backend) stopForRecovery(c context.Context, id string) error {
	be := b.services[id]
	if be == nil || be == b.primary {
		return errors.New("nonprimary recovery service required")
	}
	out, e := be.ServiceStatus(c)
	var state struct {
		Running bool `json:"running"`
	}
	if e != nil || json.Unmarshal([]byte(out), &state) != nil {
		return errors.New("recovery service state unavailable")
	}
	if !state.Running {
		return nil
	}
	v, e := be.Inject(c, scenario.Fault{ID: "recovery-quiesce", Type: scenario.FaultProcessKill, Target: id, Params: map[string]string{"mode": "crash"}})
	if e != nil || !v.Applied {
		return errors.New("recovery service stop unconfirmed")
	}
	return nil
}
func (b *Backend) injectTableLoss(c context.Context, f scenario.Fault) (runner.Injection, error) {
	v := runner.Injection{FaultID: f.ID}
	p := b.recoveryPlan
	if p == nil || f.Target != p.Config.Service || len(f.Params) != 0 || b.recoveryUsed {
		return v, errors.New("table-loss outside one declared attempt")
	}
	before, e := b.VerifySeededData(c)
	if e != nil || before == nil || !before.Passed {
		return v, errors.New("intact pre-loss data required")
	}
	b.recoveryUsed = true
	if e = b.stopForRecovery(c, f.Target); e != nil {
		return v, e
	}
	hash, e := b.recoveryOperation(c, "snapshot")
	if e != nil {
		return v, e
	}
	b.recoveryHash = hash
	if b.RecoverySink == nil {
		return v, errors.New("archive evidence sink unavailable")
	}
	if e = b.RecoverySink(sqliterecovery.Event{State: "snapshot_verified", ArchiveSHA256: hash}); e != nil {
		return v, errors.New("archive evidence persistence failed before data-loss")
	}
	// Snapshot contains the current accepted application rows, not just seed.
	if _, e = b.recoveryOperation(c, "drop"); e != nil {
		return v, e
	}
	if _, e = b.recoveryOperation(c, "missing"); e != nil {
		return v, e
	}
	b.recoveryLost = true
	if e = b.RecoverySink(sqliterecovery.Event{State: "table_loss_confirmed", ArchiveSHA256: hash}); e != nil {
		return v, errors.New("table-loss evidence persistence failed")
	}
	if _, e = b.RestartService(c, f.Target); e != nil {
		return v, e
	}
	v.Applied = true
	v.Evidence = "declared SQLite table absent; independent retained archive digest verified; unrelated data and final recovery graded separately"
	return v, nil
}
func (b *Backend) RestoreSQLiteBackup(c context.Context, id string) (string, error) {
	if !b.recoveryGrant || b.recoveryPlan == nil || id != b.recoveryPlan.Config.Service || !b.recoveryLost || b.recoveryHash == "" {
		return "", errors.New("no confirmed table-loss recovery for service")
	}
	if _, e := b.recoveryOperation(c, "missing"); e != nil {
		return "", errors.New("selected table must still be absent before restore")
	}
	if e := b.stopForRecovery(c, id); e != nil {
		return "", e
	}
	if _, e := b.recoveryOperation(c, "restore"); e != nil {
		return "", e
	}
	if _, e := b.RestartService(c, id); e != nil {
		return "", e
	}
	v, e := b.VerifySeededData(c)
	if e != nil || v == nil || !v.Passed {
		return "", fmt.Errorf("restored data verification failed")
	}
	if e = b.RecoverySink(sqliterecovery.Event{State: "restore_verified", ArchiveSHA256: b.recoveryHash}); e != nil {
		return "", errors.New("restore evidence persistence failed")
	}
	return "declared archive restored; independent data readback passed; final functional and restart grading remain separate", nil
}
