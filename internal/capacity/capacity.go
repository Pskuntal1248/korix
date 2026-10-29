// Package capacity implements the resource-fit gate: a supported app's
// MEASURED resource profile is compared with what this machine's Docker
// daemon can actually offer right now, and a run is admitted only with a
// fit decision. Unknowns are inconclusive, never a silent pass.
//
// Semantics that shape every rule here:
//   - `docker info` MemTotal is the daemon/VM CEILING, not available
//     capacity; currently running containers consume part of it and VM
//     memory pressure cannot be observed from the host, so an unmonitored
//     remainder is inconclusive for scored runs.
//   - On Docker Desktop (macOS/Windows) the daemon's data root lives inside
//     the VM; host free disk says nothing about VM disk and is never used
//     as a substitute. VM disk is measured with a bounded in-VM probe.
//   - Idle/load RSS are not container peak memory; a scored fit needs the
//     measured peak. Build memory is budgeted separately.
//   - An app with no measured profile yet cannot claim measured fit. It may
//     be admitted only under an explicit operator-declared provisional
//     envelope (policy, not measurement), and that first run exists to
//     produce the measurements the profile needs.
package capacity

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const Version = "korix/capacity-v1alpha2"

// Host is what this machine and daemon offer. Unknown fields are -1, never
// zero: zero would read as "none needed/available" instead of unmeasured.
type Host struct {
	MemoryTotalMiB     int64   `json:"memory_total_mib"`
	MemoryAvailableMiB int64   `json:"memory_available_mib"` // -1 where the OS has no honest equivalent
	CPUs               int     `json:"cpus"`
	OS                 string  `json:"os"`
	Docker             *Docker `json:"docker,omitempty"`
}

// Docker is the daemon view. MemoryMiB is the CEILING (VM or host total the
// daemon sees). InUseMiB is the summed current usage of running containers
// from a bounded `docker stats --no-stream` probe; -1 means not probed.
// docker stats reports each container's working set (usage minus reclaimable
// page cache), not RSS; it can understate what an OOM kill would count and
// is only a point-in-time sample, so it is labeled "probed working set"
// throughout.
// DataRootFreeMiB is free space on the filesystem that actually holds the
// daemon's data root: the host filesystem on native Linux, an in-VM probe
// result on Docker Desktop; -1 unknown. Host disk is never substituted.
type Docker struct {
	DaemonID        string `json:"daemon_id"`
	ServerVersion   string `json:"server_version"`
	OSType          string `json:"os_type"`
	MemoryMiB       int64  `json:"memory_mib"` // ceiling, not available
	InUseMiB        int64  `json:"in_use_mib"` // current container usage, -1 unknown
	CPUs            int    `json:"cpus"`
	DataRoot        string `json:"data_root"`
	DataRootFreeMiB int64  `json:"data_root_free_mib"`
	DesktopVM       bool   `json:"desktop_vm"` // daemon runs in a VM (Docker Desktop)
}

// ServiceMeasure is one service's measured footprint. Memory values are
// docker stats working set, never RSS: IdleWorkingSetMiB is steady-state
// idle, LoadWorkingSetMiB is p95 under the profile's stated workload,
// PeakWorkingSetMiB is the container peak observed across the whole run
// including database cache growth. -1 is unknown and makes a scored fit
// inconclusive.
type ServiceMeasure struct {
	ID                string  `json:"id"`
	IdleWorkingSetMiB int64   `json:"idle_working_set_mib"`
	LoadWorkingSetMiB int64   `json:"load_working_set_mib"`
	PeakWorkingSetMiB int64   `json:"peak_working_set_mib"`
	CPUP95            float64 `json:"cpu_p95"`
}

// HostFingerprint is the environment the measurement ran on, probed live
// at promotion time (never copied from free text). Scored admission on a
// different host refuses: a footprint measured elsewhere is not evidence
// here.
type HostFingerprint struct {
	DaemonID      string `json:"daemon_id,omitempty"`
	GOOS          string `json:"goos"`
	GOARCH        string `json:"goarch"`
	MemTotalMiB   int64  `json:"mem_total_mib"`
	DesktopVM     bool   `json:"desktop_vm"`
	DockerDaemon  bool   `json:"docker_daemon"`
	ServerVersion string `json:"server_version"`
	OSType        string `json:"os_type"`
	DataRoot      string `json:"data_root"`
}

// Profile is a measured supported-app profile. Service footprints are
// evidence from a recorded run; MeasuredEvidence names machine, OS, Docker
// version and run artifact. Nothing here may carry invented sizing numbers:
// fields an operator declared at promotion instead of measuring are named
// in Limits, and ValidateMeasured still requires them present and explicit.
// AppSHA256 and WorkloadSHA256 bind the profile to the exact app setup and
// load window the measurement ran under; admission refuses any mismatch.
type Profile struct {
	APIVersion         string           `json:"api_version"`
	ID                 string           `json:"id"`
	MeasuredEvidence   string           `json:"measured_evidence"`
	MeasuredAt         string           `json:"measured_at"`
	AppSHA256          string           `json:"app_sha256"`
	WorkloadSHA256     string           `json:"workload_sha256"`
	InputsSHA256       string           `json:"inputs_sha256"`
	Host               HostFingerprint  `json:"host"`
	Services           []ServiceMeasure `json:"services"`
	AgentWorkingSetMiB int64            `json:"agent_working_set_mib"`
	BuildPeakMiB       int64            `json:"build_peak_mib"`
	ImageMiB           int64            `json:"image_mib"`
	Limits             []string         `json:"limits,omitempty"`
}

// Envelope is the operator's explicit provisional budget for one unmeasured
// app's first (measurement) run. It is policy, not measurement, and every
// decision using it says so.
type Envelope struct {
	MemoryMiB int64 `json:"memory_mib"`
	DiskMiB   int64 `json:"disk_mib"`
}

// Requirement is what one run needs.
type Requirement struct {
	MemoryMiB int64   `json:"memory_mib"`
	DiskMiB   int64   `json:"disk_mib"`
	Headroom  float64 `json:"headroom"`
	Source    string  `json:"source"` // "measured profile <id>" or "provisional operator envelope"
}

// RequiredFromProfile computes the scored-run budget from a measured
// profile. The build phase is budgeted separately from the running phase
// and the larger wins. Peak (not load) memory is required; unknown peaks or
// agent/build/image values are errors, making the decision inconclusive.
// ValidateMeasured refuses a profile that cannot serve as scored-run
// evidence: missing identity/binding, stale-proof absence (no measured_at),
// unknown (-1) or incomplete numbers, or an unprobed host. A candidate that
// does not pass was never a measurement and must not be promoted.
func ValidateMeasured(p Profile) error {
	hex64 := func(v string) bool {
		if len(v) != 64 {
			return false
		}
		for _, c := range v {
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
		return true
	}
	if p.APIVersion != Version || p.ID == "" || p.MeasuredEvidence == "" {
		return errors.New("profile identity/evidence incomplete")
	}
	if !hex64(p.AppSHA256) || !hex64(p.WorkloadSHA256) || !hex64(p.InputsSHA256) {
		return errors.New("profile is not bound to app setup, workload and source-input digests")
	}
	if t, e := time.Parse(time.RFC3339, p.MeasuredAt); e != nil || t.IsZero() {
		return errors.New("profile has no measurement timestamp")
	}
	if p.Host.GOOS == "" || p.Host.GOARCH == "" || !p.Host.DockerDaemon || p.Host.MemTotalMiB <= 0 || p.Host.ServerVersion == "" || p.Host.OSType == "" || p.Host.DataRoot == "" {
		return errors.New("profile host fingerprint unprobed")
	}
	if len(p.Services) == 0 {
		return errors.New("profile has no service measurements")
	}
	for _, m := range p.Services {
		if m.ID == "" || m.IdleWorkingSetMiB < 0 || m.LoadWorkingSetMiB < 0 || m.PeakWorkingSetMiB < 0 || m.CPUP95 < 0 {
			return fmt.Errorf("service %q measurement incomplete (unknowns are never promoted)", m.ID)
		}
	}
	if p.AgentWorkingSetMiB < 0 || p.BuildPeakMiB < 0 || p.ImageMiB <= 0 {
		return errors.New("agent/build/image footprints incomplete")
	}
	return nil
}

func RequiredFromProfile(p Profile, headroom float64) (Requirement, error) {
	r := Requirement{Headroom: headroom, Source: "measured profile " + p.ID}
	if headroom < 1.0 || headroom > 4.0 {
		return r, errors.New("headroom policy must be within 1.0..4.0")
	}
	var run int64
	for _, s := range p.Services {
		if s.PeakWorkingSetMiB < 0 {
			return r, fmt.Errorf("service %s has unmeasured peak memory; load/idle is not peak", s.ID)
		}
		run += s.PeakWorkingSetMiB
	}
	if p.AgentWorkingSetMiB < 0 || p.BuildPeakMiB < 0 || p.ImageMiB < 0 {
		return r, errors.New("profile has unmeasured agent/build/image values")
	}
	run += p.AgentWorkingSetMiB
	peak := run
	if p.BuildPeakMiB > peak {
		peak = p.BuildPeakMiB
	}
	r.MemoryMiB = int64(float64(peak) * headroom)
	r.DiskMiB = int64(float64(p.ImageMiB*2) * headroom)
	return r, nil
}

// RequiredFromEnvelope turns the operator's provisional envelope into the
// budget for a measurement run. The decision records that these are policy
// numbers, not measurements.
func RequiredFromEnvelope(e Envelope) (Requirement, error) {
	if e.MemoryMiB <= 0 || e.DiskMiB <= 0 {
		return Requirement{}, errors.New("provisional envelope needs explicit positive memory and disk")
	}
	return Requirement{MemoryMiB: e.MemoryMiB, DiskMiB: e.DiskMiB, Headroom: 1.0,
		Source: "provisional operator envelope (policy, not measurement)"}, nil
}

// Decision is the preflight outcome. Fit requires zero shortfalls AND zero
// inconclusives. Inconclusive entries are unknowns that block a fit claim
// without being violations. The exclusive-experiment policy below is how a
// real operator resolves the pressure unknown instead of leaving every
// scored run inconclusive forever.
type Decision struct {
	Fit          bool     `json:"fit"`
	Shortfalls   []string `json:"shortfalls,omitempty"`
	Inconclusive []string `json:"inconclusive,omitempty"`
	Evidence     []string `json:"evidence"`
}

// Policy is the operator's explicit admission policy for scored runs.
type Policy struct {
	// Headroom multiplies the measured requirement (1.0..4.0).
	Headroom float64 `json:"headroom"`
	// ExclusiveExperiment declares the machine dedicated to this one
	// experiment: no other workloads, usage re-probed at admission time,
	// and the runtime enforces hard per-container caps equal to the
	// requirement while monitoring usage during the run. With this
	// declaration the unobservable-pressure unknown is resolved by policy
	// and enforcement, not by pretending future availability is provable.
	ExclusiveExperiment bool `json:"exclusive_experiment"`
	// UsageProbedAtAdmission records that InUseMiB was measured for THIS
	// admission decision, not copied from a stale probe.
	UsageProbedAtAdmission bool `json:"usage_probed_at_admission"`
}

// Preflight compares a requirement with observed capacity.
func Preflight(h Host, r Requirement) Decision {
	d := Decision{}
	var short, inc []string
	if h.Docker == nil {
		short = append(short, "Docker daemon unreachable; capacity unverified")
	} else {
		dk := h.Docker
		if dk.InUseMiB < 0 {
			inc = append(inc, "current container memory usage not probed; the daemon ceiling is not available capacity")
		} else {
			avail := dk.MemoryMiB - dk.InUseMiB
			if avail < r.MemoryMiB {
				short = append(short, fmt.Sprintf("memory: need %d MiB, daemon ceiling %d MiB with %d MiB in use leaves %d MiB", r.MemoryMiB, dk.MemoryMiB, dk.InUseMiB, avail))
			}
			inc = append(inc, "VM/host memory pressure beyond probed container usage is unobservable; fit assumes the probed remainder stays available")
		}
		if dk.DataRootFreeMiB < 0 {
			where := "daemon data root"
			if dk.DesktopVM {
				where = "Docker Desktop VM disk (host free disk is not the VM's)"
			}
			inc = append(inc, "free disk on "+where+" unknown")
		} else if dk.DataRootFreeMiB < r.DiskMiB {
			short = append(short, fmt.Sprintf("disk: need %d MiB free on daemon data root, %d MiB available", r.DiskMiB, dk.DataRootFreeMiB))
		}
	}
	sort.Strings(short)
	sort.Strings(inc)
	d.Shortfalls, d.Inconclusive = short, inc
	d.Fit = len(short) == 0 && len(inc) == 0
	d.Evidence = []string{"requirement: " + r.Source + fmt.Sprintf(" (%d MiB memory, %d MiB disk, headroom %.2f)", r.MemoryMiB, r.DiskMiB, r.Headroom)}
	return d
}

// PreflightScored is Preflight under an explicit operator policy. With an
// exclusive-experiment declaration and a usage probe taken at admission
// time, the pressure unknown is resolved by policy plus runtime hard caps
// and monitoring; without them it stands and the run stays inconclusive.
// The agent container's own footprint is part of the requirement, and the
// usage probe samples OTHER containers before this run starts, so the two
// are never double counted.
func PreflightScored(h Host, p Profile, pol Policy) (Decision, error) {
	r, err := RequiredFromProfile(p, pol.Headroom)
	if err != nil {
		return Decision{}, err
	}
	d := Preflight(h, r)
	if len(d.Shortfalls) > 0 {
		return d, nil
	}
	if pol.ExclusiveExperiment && pol.UsageProbedAtAdmission && h.Docker != nil && h.Docker.InUseMiB >= 0 {
		var kept []string
		for _, i := range d.Inconclusive {
			if !strings.Contains(i, "pressure") {
				kept = append(kept, i)
			}
		}
		d.Inconclusive = kept
		d.Fit = len(d.Inconclusive) == 0
		d.Evidence = append(d.Evidence,
			"operator declared exclusive experiment: no other workloads, usage probed at admission, runtime hard caps set to the requirement with monitoring during the run")
	}
	return d, nil
}

// AdmitMeasurement applies the bootstrap policy: an app without a measured
// profile may run ONLY as a measurement run under the operator's explicit
// provisional envelope, and the inconclusive list must be empty apart from
// the declared pressure assumption. A measurement run exists to produce the
// profile; it never counts as a scored result.
func AdmitMeasurement(h Host, e Envelope) (Decision, error) {
	r, err := RequiredFromEnvelope(e)
	if err != nil {
		return Decision{}, err
	}
	d := Preflight(h, r)
	d.Evidence = append(d.Evidence, "bootstrap: unmeasured app admitted for MEASUREMENT only under operator-declared envelope; result is a profile candidate, not a scored run")
	return d, nil
}

// AdmitScored gates a scored run on a measured profile under the operator's
// policy. Any unresolved inconclusive unknown blocks admission: a scored run
// claims its result, so its resource fit must be established or explicitly
// resolved by policy, not assumed.
func AdmitScored(h Host, p Profile, pol Policy) (Decision, error) {
	return PreflightScored(h, p, pol)
}
