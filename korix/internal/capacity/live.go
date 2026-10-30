package capacity

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strings"
	"time"
)

// CommandRunner executes a bounded Docker CLI read. ProbeLiveWith never invokes
// a shell, starts a container, pulls an image or reads model credentials.
const LiveInfoFormat = `{"ID":{{json .ID}},"ServerVersion":{{json .ServerVersion}},"OSType":{{json .OSType}},"OperatingSystem":{{json .OperatingSystem}},"MemTotal":{{json .MemTotal}},"NCPU":{{json .NCPU}},"DockerRootDir":{{json .DockerRootDir}}}`

type CommandRunner func(context.Context, ...string) ([]byte, error)

// ProbeLive joins the host facts with current daemon ceiling and container
// working-set usage. Daemon filesystem free space stays unknown: docker info
// and docker system df do not measure free space in Docker Desktop's VM.
// Consequently this probe alone cannot establish a scored/measurement fit.
func ProbeLive() Host {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return ProbeLiveWith(ctx, ProbeHost(), func(ctx context.Context, args ...string) ([]byte, error) {
		raw, err := dockercli.OSResourceRead(ctx, args...)
		return []byte(raw), err
	})
}
func ProbeLiveWith(ctx context.Context, h Host, run CommandRunner) Host {
	h.Docker = nil
	raw, err := run(ctx, "info", "--format", LiveInfoFormat)
	if err != nil {
		return h
	}
	var identity struct {
		OperatingSystem string `json:"OperatingSystem"`
	}
	if json.Unmarshal(raw, &identity) != nil {
		return h
	}
	dk, err := ParseDockerInfo(raw, -1, strings.Contains(strings.ToLower(identity.OperatingSystem), "docker desktop"))
	if err != nil {
		return h
	}
	h.Docker = dk
	rows, err := run(ctx, "stats", "--no-stream", "--format", "{{json .}}")
	if err != nil {
		return h
	}
	usage, err := SumStatsUsageMiB(strings.Split(string(rows), "\n"))
	if err == nil {
		dk.InUseMiB = usage
	}
	return h
}
