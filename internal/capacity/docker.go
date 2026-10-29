package capacity

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ParseDockerInfo reads the JSON form of `docker info --format '{{json .}}'`
// into daemon capacity. MemTotal is the CEILING the daemon (or its VM) can
// hand to containers, not available capacity. desktopVM must be set by the
// caller when the daemon runs inside a Docker Desktop VM (the OperatingSystem
// field names it, e.g. "Docker Desktop"); in-VM disk stays unknown until a
// bounded in-VM probe supplies it.
func ParseDockerInfo(b []byte, dataRootFreeMiB int64, desktopVM bool) (*Docker, error) {
	var raw struct {
		ID            string `json:"ID"`
		ServerVersion string `json:"ServerVersion"`
		OSType        string `json:"OSType"`
		MemTotal      int64  `json:"MemTotal"`
		NCPU          int    `json:"NCPU"`
		DockerRootDir string `json:"DockerRootDir"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	if raw.ServerVersion == "" || raw.MemTotal <= 0 || raw.NCPU <= 0 {
		return nil, errors.New("docker info missing version, memory or CPU; capacity unknown")
	}
	return &Docker{
		DaemonID:        raw.ID,
		ServerVersion:   raw.ServerVersion,
		OSType:          raw.OSType,
		MemoryMiB:       raw.MemTotal / (1 << 20),
		InUseMiB:        -1,
		CPUs:            raw.NCPU,
		DataRoot:        raw.DockerRootDir,
		DataRootFreeMiB: dataRootFreeMiB,
		DesktopVM:       desktopVM,
	}, nil
}

// SumStatsUsageMiB reads NDJSON lines from `docker stats --no-stream
// --format '{{json .}}'` and sums current container memory usage. This is
// the probe that turns the daemon ceiling into an observed remainder.
func SumStatsUsageMiB(lines []string) (int64, error) {
	var total float64
	seen := 0
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		var raw struct {
			MemUsage string `json:"MemUsage"`
		}
		if err := json.Unmarshal([]byte(ln), &raw); err != nil {
			return -1, err
		}
		// "MemUsage":"123.4MiB / 4GiB" - take the left side.
		left := strings.TrimSpace(strings.SplitN(raw.MemUsage, "/", 2)[0])
		v, err := parseMiB(left)
		if err != nil {
			return -1, err
		}
		total += v
		seen++
	}
	if seen == 0 {
		return 0, nil
	}
	return int64(total + 0.5), nil
}

func parseMiB(s string) (float64, error) {
	units := []struct {
		suffix string
		mult   float64
	}{{"TiB", 1 << 20}, {"GiB", 1 << 10}, {"MiB", 1}, {"KiB", 1.0 / 1024}, {"B", 1.0 / (1 << 20)}}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			var v float64
			if _, err := fmt.Sscanf(strings.TrimSpace(strings.TrimSuffix(s, u.suffix)), "%g", &v); err != nil {
				return 0, err
			}
			return v * u.mult, nil
		}
	}
	return 0, errors.New("unknown memory unit: " + s)
}
