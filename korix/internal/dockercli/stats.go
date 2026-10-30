package dockercli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// StatsSample is one `docker stats --no-stream` row for one container. MemBytes
// is the working-set half of the MemUsage field (docker stats already reports
// usage minus inactive file cache on cgroup v2; it is NOT RSS and can
// understate OOM-kill accounting).
type StatsSample struct {
	Name     string
	MemBytes int64
	CPUPct   float64
}

// PsNamesArgs lists container names carrying this run's label.
func PsNamesArgs(runID string) ([]string, error) {
	if !ValidRunID(runID) {
		return nil, errors.New("invalid run id")
	}
	return []string{"ps", "--filter", "label=" + LabelRun + "=" + runID, "--format", "{{.Names}}"}, nil
}

// StatsArgs builds one non-streaming `docker stats` read for the named
// containers, one JSON object per line.
func StatsArgs(names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, errors.New("no containers to sample")
	}
	a := []string{"stats", "--no-stream", "--format", "{{json .}}"}
	return append(a, names...), nil
}

// unitBytes parses docker's human sizes ("1.234MiB", "512KiB", "2.1GiB", "1024B").
func unitBytes(s string) (int64, error) {
	units := []struct {
		suffix string
		mult   float64
	}{
		{"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10},
		{"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"B", 1},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, u.suffix)), 64)
			if err != nil {
				return 0, fmt.Errorf("parse size %q: %w", s, err)
			}
			return int64(n*u.mult + 0.5), nil
		}
	}
	return 0, fmt.Errorf("size %q has no known unit", s)
}

// ParseStatsLine parses one `{{json .}}` stats row. Fields come from
// docker's stats format: Name, MemUsage ("used / limit"), CPUPerc ("0.07%").
func ParseStatsLine(line string) (StatsSample, error) {
	var row struct {
		Name     string `json:"Name"`
		MemUsage string `json:"MemUsage"`
		CPUPerc  string `json:"CPUPerc"`
	}
	var s StatsSample
	if err := json.Unmarshal([]byte(line), &row); err != nil {
		return s, fmt.Errorf("parse docker stats row: %w", err)
	}
	if row.Name == "" {
		return s, errors.New("docker stats row has no container name")
	}
	used, _, _ := strings.Cut(row.MemUsage, "/")
	used = strings.TrimSpace(used)
	if used == "" {
		return s, fmt.Errorf("docker stats row for %s has no memory usage", row.Name)
	}
	b, err := unitBytes(used)
	if err != nil {
		return s, err
	}
	cpu, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(row.CPUPerc), "%"), 64)
	if err != nil {
		return s, fmt.Errorf("parse cpu percent %q: %w", row.CPUPerc, err)
	}
	return StatsSample{Name: row.Name, MemBytes: b, CPUPct: cpu}, nil
}
