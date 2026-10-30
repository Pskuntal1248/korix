package capacity

import (
	"runtime"
	"strings"
	"testing"
)

func measured() Profile {
	return Profile{
		APIVersion: Version, ID: "flaskr-tutorial", MeasuredEvidence: "fixture",
		Services:           []ServiceMeasure{{ID: "app", IdleWorkingSetMiB: 40, LoadWorkingSetMiB: 90, PeakWorkingSetMiB: 120, CPUP95: 0.2}},
		AgentWorkingSetMiB: 300, BuildPeakMiB: 700, ImageMiB: 180,
	}
}

func daemon(mem, inuse, diskfree int64, desktop bool) *Docker {
	return &Docker{ServerVersion: "28.3.2", OSType: "linux", MemoryMiB: mem, InUseMiB: inuse,
		DataRootFreeMiB: diskfree, DesktopVM: desktop}
}

func TestProfileRequirementUsesPeakNotLoad(t *testing.T) {
	r, err := RequiredFromProfile(measured(), 1.25)
	if err != nil {
		t.Fatal(err)
	}
	// running: 120 peak + 300 agent = 420; build peak 700 wins; x1.25 = 875.
	if r.MemoryMiB != 875 {
		t.Fatalf("memory %d, want 875", r.MemoryMiB)
	}
}

func TestUnmeasuredPeakBlocksScoredRequirement(t *testing.T) {
	p := measured()
	p.Services[0].PeakWorkingSetMiB = -1
	if _, err := RequiredFromProfile(p, 1.25); err == nil {
		t.Fatal("scored requirement accepted load/idle as peak")
	}
}

func TestCeilingIsNotAvailable(t *testing.T) {
	h := Host{Docker: daemon(4096, 3800, 50000, false)}
	r, _ := RequiredFromProfile(measured(), 1.25) // needs 875
	d := Preflight(h, r)
	if d.Fit {
		t.Fatal("fit with 296 MiB real remainder")
	}
	if !strings.Contains(strings.Join(d.Shortfalls, ";"), "296") {
		t.Fatalf("shortfall should name remainder: %v", d.Shortfalls)
	}
}

func TestUnprobedUsageIsInconclusiveNotFit(t *testing.T) {
	h := Host{Docker: daemon(8192, -1, 50000, false)}
	r, _ := RequiredFromProfile(measured(), 1.25)
	d := Preflight(h, r)
	if d.Fit {
		t.Fatal("ceiling treated as available without usage probe")
	}
	if len(d.Inconclusive) == 0 {
		t.Fatal("missing inconclusive entry")
	}
}

func TestDesktopVMDiskUnknownNeverUsesHostDisk(t *testing.T) {
	h := Host{MemoryTotalMiB: 16384, MemoryAvailableMiB: 9000, Docker: daemon(8192, 100, -1, true)}
	r, _ := RequiredFromProfile(measured(), 1.25)
	d := Preflight(h, r)
	joined := strings.Join(d.Inconclusive, ";")
	if !strings.Contains(joined, "VM disk") {
		t.Fatalf("host disk leaked into VM fit: %v", d)
	}
}

func TestMeasurementBootstrapLabelsPolicyNotMeasurement(t *testing.T) {
	d, err := AdmitMeasurement(Host{Docker: daemon(8192, 100, 50000, false)}, Envelope{MemoryMiB: 1024, DiskMiB: 2048})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(d.Evidence, ";"), "MEASUREMENT only") {
		t.Fatalf("bootstrap label missing: %v", d.Evidence)
	}
	if _, err = AdmitMeasurement(Host{}, Envelope{}); err == nil {
		t.Fatal("empty envelope accepted")
	}
}

func TestScoredAdmissionRefusesAnyInconclusive(t *testing.T) {
	h := Host{Docker: daemon(8192, -1, 50000, false)}
	d, err := AdmitScored(h, measured(), Policy{Headroom: 1.25, ExclusiveExperiment: true, UsageProbedAtAdmission: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.Fit {
		t.Fatal("scored run admitted with unknown usage")
	}
}

func TestExclusivePolicyResolvesPressureUnknown(t *testing.T) {
	h := Host{Docker: daemon(8192, 100, 50000, false)}
	pol := Policy{Headroom: 1.25, ExclusiveExperiment: true, UsageProbedAtAdmission: true}
	d, err := AdmitScored(h, measured(), pol)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Shortfalls) != 0 {
		t.Fatalf("unexpected shortfalls: %v", d.Shortfalls)
	}
	if !d.Fit {
		t.Fatalf("exclusive policy with fresh probe should fit: %v", d.Inconclusive)
	}
	joined := ""
	for _, e := range d.Evidence {
		joined += e
	}
	if !strings.Contains(joined, "exclusive experiment") {
		t.Fatal("policy evidence missing")
	}
}

func TestNoPolicyMeansPressureUnknownStands(t *testing.T) {
	h := Host{Docker: daemon(8192, 100, 50000, false)}
	d, err := AdmitScored(h, measured(), Policy{Headroom: 1.25})
	if err != nil {
		t.Fatal(err)
	}
	if d.Fit {
		t.Fatal("fit claimed while pressure assumption stands without policy")
	}
}

func TestExclusivePolicyWithoutFreshProbeDoesNotFit(t *testing.T) {
	h := Host{Docker: daemon(8192, 100, 50000, false)}
	d, err := AdmitScored(h, measured(), Policy{Headroom: 1.25, ExclusiveExperiment: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.Fit {
		t.Fatal("stale usage accepted under exclusive policy")
	}
}

func TestProbeHostLinuxReadsMeminfo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("/proc/meminfo is Linux-only; other host probes keep unavailable capacity unknown")
	}
	h := ProbeHost()
	if h.CPUs < 1 || h.MemoryTotalMiB <= 0 || h.MemoryAvailableMiB <= 0 {
		t.Fatalf("linux probe incomplete: %+v", h)
	}
}

func TestSumStatsUsage(t *testing.T) {
	lines := []string{
		`{"MemUsage":"100MiB / 4GiB"}`,
		`{"MemUsage":"1GiB / 4GiB"}`,
	}
	v, err := SumStatsUsageMiB(lines)
	if err != nil {
		t.Fatal(err)
	}
	if v != 1124 {
		t.Fatalf("usage %d, want 1124", v)
	}
	if _, err = SumStatsUsageMiB([]string{`{"MemUsage":"soon"}`}); err == nil {
		t.Fatal("bad unit accepted")
	}
}

func TestParseDockerInfoDesktopFlag(t *testing.T) {
	b := []byte(`{"ServerVersion":"28.3.2","OSType":"linux","MemTotal":4294967296,"NCPU":4,"DockerRootDir":"/var/lib/docker"}`)
	d, err := ParseDockerInfo(b, -1, true)
	if err != nil {
		t.Fatal(err)
	}
	if d.MemoryMiB != 4096 || !d.DesktopVM || d.InUseMiB != -1 || d.DataRootFreeMiB != -1 {
		t.Fatalf("%+v", d)
	}
	if _, err = ParseDockerInfo([]byte(`{"OSType":"linux"}`), 0, false); err == nil {
		t.Fatal("incomplete docker info accepted")
	}
}
