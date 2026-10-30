package capacity

import "sort"

// Sample is one recorded observation of one service during a run. Phase is
// the operator-labeled run window: "build", "idle" (steady state before
// workload), "load" (stated workload running), or any later custom label.
// WorkingSetBytes is the docker stats working set at that instant - NOT
// RSS; it can understate OOM-kill accounting. Profiles aggregated from
// samples must carry that limit.
type Sample struct {
	Service         string  `json:"service"`
	Phase           string  `json:"phase"`
	WorkingSetBytes int64   `json:"working_set_bytes"`
	CPUPercent      float64 `json:"cpu_percent"`
}

// PhaseIdle and PhaseLoad are the two windows a measured profile needs.
const (
	PhaseBuild = "build"
	PhaseIdle  = "idle"
	PhaseLoad  = "load"
)

// mib converts bytes to whole MiB, rounding up so a nonzero observation
// never becomes zero.
func mib(b int64) int64 {
	if b <= 0 {
		return 0
	}
	return (b + 1<<20 - 1) / (1 << 20)
}

// percentile is nearest-rank on sorted ascending values; empty is -1.
func percentile(sorted []int64, pct int) int64 {
	if len(sorted) == 0 {
		return -1
	}
	rank := (pct*len(sorted) + 99) / 100
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

func percentileFloat(sorted []float64, pct int) float64 {
	if len(sorted) == 0 {
		return -1
	}
	rank := (pct*len(sorted) + 99) / 100
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// Aggregate folds one service's recorded samples into a ServiceMeasure.
// Idle is the p50 of the idle window, Load the p95 of the load window, Peak
// the maximum across every non-build window (including cache growth after
// the workload). Build-window samples are excluded from every field: build
// memory is budgeted separately via AggregateBuildPeak and build CPU is not
// captured at all (a stated limit). Any window without samples yields -1
// (unknown) and blocks scored admission; it is never substituted with
// another window's number.
func Aggregate(id string, samples []Sample) ServiceMeasure {
	m := ServiceMeasure{ID: id, IdleWorkingSetMiB: -1, LoadWorkingSetMiB: -1, PeakWorkingSetMiB: -1, CPUP95: -1}
	var idle, load []int64
	var cpu []float64
	var peak int64 = -1
	for _, s := range samples {
		if s.Service != id {
			continue
		}
		b := mib(s.WorkingSetBytes)
		switch s.Phase {
		case PhaseBuild:
			continue // build memory is budgeted separately via AggregateBuildPeak
		case PhaseIdle:
			idle = append(idle, b)
		case PhaseLoad:
			load = append(load, b)
		}
		if b > peak {
			peak = b
		}
		cpu = append(cpu, s.CPUPercent)
	}
	sort.Slice(idle, func(i, j int) bool { return idle[i] < idle[j] })
	sort.Slice(load, func(i, j int) bool { return load[i] < load[j] })
	sort.Float64s(cpu)
	if v := percentile(idle, 50); v >= 0 {
		m.IdleWorkingSetMiB = v
	}
	if v := percentile(load, 95); v >= 0 {
		m.LoadWorkingSetMiB = v
	}
	m.PeakWorkingSetMiB = peak
	m.CPUP95 = percentileFloat(cpu, 95)
	return m
}

// AggregateBuildPeak is the largest single-service working set observed
// during the build window. It is a LOWER BOUND on true build cost (image
// pulls and builder overhead outside sampled containers are not counted);
// admission treats it as evidence with that limit named, never as a safe
// total.
func AggregateBuildPeak(samples []Sample) int64 {
	var peak int64 = -1
	for _, s := range samples {
		if s.Phase != PhaseBuild {
			continue
		}
		if b := mib(s.WorkingSetBytes); b > peak {
			peak = b
		}
	}
	return peak
}

// SamplesLimit is the Limits entry every sample-derived profile must carry.
const SamplesLimit = "memory values are docker stats working-set samples, not RSS; they can understate OOM-kill accounting and are point-in-time; build-window CPU is not captured"
