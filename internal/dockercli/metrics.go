package dockercli

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const MetricsInspectFormat = `{"id":{{json .ID}},"labels":{{json .Config.Labels}},"memory":{{json .HostConfig.Memory}},"nano_cpus":{{json .HostConfig.NanoCPUs}},"pids_limit":{{json .HostConfig.PidsLimit}},"running":{{json .State.Running}}}`
const MetricsSampleFormat = `{"id":{{json .ID}},"cpu":{{json .CPUPerc}},"memory":{{json .MemUsage}},"pids":{{json .PIDs}}}`

// ObserveMetrics reads a fixed controller-owned container then addresses stats by
// its verified immutable ID. It returns selected numeric observations only.
// Single-app deployments can have zero CPU quota and unlimited PIDs; graph
// contracts require finite limits. A sample is not history or throttling proof.
func ObserveMetrics(c context.Context, reader Exec, name, runID string, requireFiniteLimits bool) (string, error) {
	if reader == nil || name == "" || !ValidRunID(runID) {
		return "", errors.New("resource scope unavailable")
	}
	raw, e := reader(c, "container", "inspect", "--format", MetricsInspectFormat, name)
	var v struct {
		ID                          string
		Labels                      map[string]string
		Memory, NanoCPUs, PIDsLimit int64
		Running                     bool
	}
	// Explicit tags distinguish Docker's selected numeric names.
	var wire struct {
		ID      string            `json:"id"`
		Labels  map[string]string `json:"labels"`
		Memory  int64             `json:"memory"`
		CPU     int64             `json:"nano_cpus"`
		PIDs    int64             `json:"pids_limit"`
		Running bool              `json:"running"`
	}
	if e != nil || len(raw) > 8192 || json.Unmarshal([]byte(raw), &wire) != nil {
		return "", errors.New("service resource identity unavailable")
	}
	v.ID = wire.ID
	v.Labels = wire.Labels
	v.Memory = wire.Memory
	v.NanoCPUs = wire.CPU
	v.PIDsLimit = wire.PIDs
	v.Running = wire.Running
	if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(v.ID) || v.Labels[LabelRun] != runID || v.Labels[LabelManaged] != "true" || v.Labels[LabelRole] != "app" || !v.Running || v.Memory <= 0 || v.NanoCPUs < 0 || v.PIDsLimit < -1 || (requireFiniteLimits && (v.NanoCPUs <= 0 || v.PIDsLimit <= 0)) {
		return "", errors.New("service resource ownership/state/limits unverified")
	}
	raw, e = reader(c, "stats", "--no-stream", "--no-trunc", "--format", MetricsSampleFormat, v.ID)
	var stats struct{ ID, CPU, Memory, PIDs string }
	if e != nil || len(raw) > 2048 || json.Unmarshal([]byte(raw), &stats) != nil || stats.ID != v.ID {
		return "", errors.New("service resource sample unavailable")
	}
	cpu, e := strconv.ParseFloat(strings.TrimSuffix(stats.CPU, "%"), 64)
	mem := strings.Split(stats.Memory, " / ")
	pids, pe := strconv.ParseInt(stats.PIDs, 10, 64)
	if e != nil || !strings.HasSuffix(stats.CPU, "%") || math.IsNaN(cpu) || math.IsInf(cpu, 0) || cpu < 0 || cpu > 100000 || pe != nil || pids < 0 || len(mem) != 2 {
		return "", errors.New("service resource sample malformed")
	}
	used, e := metricBytes(mem[0])
	if e != nil {
		return "", e
	}
	limit, e := metricBytes(mem[1])
	if e != nil {
		return "", e
	}
	out, e := json.Marshal(struct {
		At                  string  `json:"observed_at"`
		CPU                 float64 `json:"cpu_percent"`
		MemoryBytes         int64   `json:"memory_usage_bytes"`
		ReportedMemoryLimit int64   `json:"stats_memory_limit_bytes"`
		PIDs                int64   `json:"processes_and_threads"`
		MemoryLimit         int64   `json:"configured_memory_limit_bytes"`
		CPUQuota            int64   `json:"configured_nano_cpus"`
		PIDLimit            int64   `json:"configured_pids_limit"`
		Scope               string  `json:"scope"`
	}{time.Now().UTC().Format(time.RFC3339Nano), cpu, used, limit, pids, v.Memory, v.NanoCPUs, v.PIDsLimit, "one Docker CLI sample; zero CPU quota or nonpositive PID limit means unlimited; memory subtracts cache on Linux; CPU usage is not CFS throttling evidence; no history or Prometheus"})
	return string(out), e
}
func metricBytes(s string) (int64, error) {
	re := regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(B|kB|KB|MB|GB|TB|KiB|MiB|GiB|TiB)$`)
	m := re.FindStringSubmatch(s)
	if len(m) != 3 {
		return 0, errors.New("resource byte sample malformed")
	}
	n, e := strconv.ParseFloat(m[1], 64)
	units := map[string]float64{"B": 1, "kB": 1e3, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12, "KiB": 1024, "MiB": 1048576, "GiB": 1073741824, "TiB": 1099511627776}
	v := n * units[m[2]]
	if e != nil || math.IsInf(v, 0) || math.IsNaN(v) || v < 0 || v > float64(1<<60) {
		return 0, errors.New("resource byte sample out of bounds")
	}
	return int64(v), nil
}
