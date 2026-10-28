package graphbackend

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strings"
)

func (b *Backend) configOperation(c context.Context, op, key, value string) (map[string]string, error) {
	p := b.configPlan
	if p == nil {
		return nil, errors.New("JSON config absent")
	}
	volume := "korix-" + b.RunID + "-" + p.Config.Volume
	out, e := b.Exec(c, "volume", "inspect", volume)
	var vols []struct {
		Name   string
		Labels map[string]string
	}
	if e != nil || json.Unmarshal([]byte(out), &vols) != nil || len(vols) != 1 || vols[0].Name != volume || vols[0].Labels[dockercli.LabelRun] != b.RunID || vols[0].Labels[dockercli.LabelManaged] != "true" {
		return nil, errors.New("config volume ownership unverified")
	}
	if op == "seed" {
		attached, e := b.Exec(c, "ps", "-aq", "--filter", "volume="+volume)
		if e != nil || strings.TrimSpace(attached) != "" {
			return nil, errors.New("config seed volume already attached or unknown")
		}
	}
	values, e := configfile.Run(c, *p, op, key, value, func(c context.Context, argv ...string) (string, error) {
		name := "korix-config-" + b.RunID
		args, e := dockercli.RunArgs(dockercli.RunSpec{Name: name, Image: "python:3.12-alpine", Labels: dockercli.Labels(b.RunID, "config-helper"), Network: "none", ReadOnly: true, MemoryMB: 64, CPUs: "0.25", PIDs: 16, Volumes: []dockercli.VolumeMount{{Name: volume, Target: p.Mount, NoCopy: true, ReadOnly: op == "read"}}, Command: argv})
		if e != nil {
			return "", e
		}
		args = append(args[:1], args[2:]...)
		args = append(args[:1], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}, args[1:]...)...)
		result, runErr := b.Exec(c, args...)
		id, idErr := dockercli.ContainerImage(c, b.Exec, name)
		if idErr == nil {
			b.Images = append(b.Images, dockercli.ImageIdentity{Role: "config-helper", Service: p.Config.Service, Requested: "python:3.12-alpine", LocalID: id})
		}
		_, removeErr := b.Exec(c, "rm", "-f", name)
		if runErr != nil || idErr != nil || removeErr != nil {
			return "", errors.New("config helper execution/identity/cleanup unavailable")
		}
		return result, nil
	})
	return values, e
}
func (b *Backend) SetServiceConfig(c context.Context, id, key, value string) (string, error) {
	if b.configPlan == nil || id != b.configPlan.Config.Service || !b.configKeys[key] {
		return "", errors.New("JSON config outside key scope")
	}
	values, e := b.configOperation(c, "set", key, value)
	if e != nil || values[key] != value {
		return "", errors.New("JSON config update unconfirmed")
	}
	return "declared JSON config key updated and read back; value withheld; app reload/restart and functional grading remain separate", nil
}
