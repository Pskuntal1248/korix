package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/capacity"
)

func promoteFixture(t *testing.T, dir string, mutate func(map[string]any)) string {
	t.Helper()
	rep := map[string]any{
		"executed": true, "run_exit_code": 0, "cleanup_verified": true,
		"measurement_host": capacity.HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, DockerDaemon: true, MemTotalMiB: 8192, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"},
		"app_sha256":       strings.Repeat("a", 64), "workload_sha256": strings.Repeat("b", 64), "inputs_sha256": strings.Repeat("c", 64),
		"measured_at":      time.Now().UTC().Format(time.RFC3339),
		"baseline_traffic": map[string]any{"samples": 2, "requests": 4, "failed": 0, "verified": true},
		"measured_profile_candidate": map[string]any{
			"services":       []capacity.ServiceMeasure{{ID: "app", IdleWorkingSetMiB: 1, LoadWorkingSetMiB: 2, PeakWorkingSetMiB: 3, CPUP95: 1}},
			"build_peak_mib": 20, "sample_count": 12,
		},
	}
	if mutate != nil {
		mutate(rep)
	}
	b, _ := json.Marshal(rep)
	p := filepath.Join(dir, "bootstrap.json")
	if e := os.WriteFile(p, b, 0o600); e != nil {
		t.Fatal(e)
	}
	return p
}

func stubPromoteProbe(t *testing.T) {
	t.Helper()
	old := probeHostLive
	probeHostLive = func() capacity.Host {
		return capacity.Host{Docker: &capacity.Docker{MemoryMiB: 8192, InUseMiB: 0, DataRootFreeMiB: 40960, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"}}
	}
	t.Cleanup(func() { probeHostLive = old })
}

func TestProfilePromote(t *testing.T) {
	stubPromoteProbe(t)
	dir := t.TempDir()
	cand := promoteFixture(t, dir, nil)
	outP := filepath.Join(dir, "profile.json")
	var out, errw bytes.Buffer
	code := profilePromoteCmd([]string{"--candidate", cand, "--id", "p1", "--evidence", "test host, docker 27, run artifact t", "--agent-working-set-mib", "100", "--image-mib", "50", "--out", outP}, &out, &errw)
	if code != 0 {
		t.Fatalf("promote exit %d: %s", code, errw.String())
	}
	b, e := os.ReadFile(outP)
	if e != nil {
		t.Fatal(e)
	}
	var prof capacity.Profile
	if e = json.Unmarshal(b, &prof); e != nil {
		t.Fatal(e)
	}
	if e = capacity.ValidateMeasured(prof); e != nil {
		t.Fatal("promoted profile must validate:", e)
	}
	if prof.BuildPeakMiB != 20 {
		t.Fatal("build MiB must not be divided or unknown converted to zero")
	}
	if prof.Host.GOOS != runtime.GOOS || !prof.Host.DockerDaemon {
		t.Fatal("host fingerprint must be probed live")
	}
	var out2, errw2 bytes.Buffer
	if code = profilePromoteCmd([]string{"--candidate", cand, "--id", "p1", "--evidence", "x", "--agent-working-set-mib", "100", "--image-mib", "50", "--out", outP}, &out2, &errw2); code == 0 {
		t.Fatal("must refuse to overwrite evidence")
	}
}

func TestProfilePromoteRefuses(t *testing.T) {
	stubPromoteProbe(t)
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"unknown-build", func(r map[string]any) { r["measured_profile_candidate"].(map[string]any)["build_peak_mib"] = -1 }},
		{"missing-build", func(r map[string]any) { delete(r["measured_profile_candidate"].(map[string]any), "build_peak_mib") }},
		{"unknown-cleanup", func(r map[string]any) { delete(r, "cleanup_verified") }},
		{"wrong-host", func(r map[string]any) { delete(r, "measurement_host") }},
		{"failed-run", func(r map[string]any) { r["run_exit_code"] = 1 }},
		{"no-timestamp", func(r map[string]any) { delete(r, "measured_at") }},
		{"no-samples", func(r map[string]any) { r["measured_profile_candidate"].(map[string]any)["sample_count"] = 0 }},
		{"failed-traffic", func(r map[string]any) { r["baseline_traffic"].(map[string]any)["failed"] = 1 }},
		{"unverified-traffic", func(r map[string]any) { delete(r, "baseline_traffic") }},
		{"unknown-measure", func(r map[string]any) {
			r["measured_profile_candidate"].(map[string]any)["services"] = []capacity.ServiceMeasure{{ID: "app", LoadWorkingSetMiB: -1}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cand := promoteFixture(t, dir, tc.mutate)
			var out, errw bytes.Buffer
			if code := profilePromoteCmd([]string{"--candidate", cand, "--id", "p1", "--evidence", "x", "--agent-working-set-mib", "100", "--image-mib", "50", "--out", filepath.Join(dir, "p.json")}, &out, &errw); code == 0 {
				t.Fatal("must refuse")
			}
		})
	}
}
func TestProfilePromoteUnknownBuildNeedsExplicitDeclaredAllowance(t *testing.T) {
	stubPromoteProbe(t)
	dir := t.TempDir()
	cand := promoteFixture(t, dir, func(r map[string]any) { r["measured_profile_candidate"].(map[string]any)["build_peak_mib"] = -1 })
	outP := filepath.Join(dir, "profile.json")
	var out, errw bytes.Buffer
	args := []string{"--candidate", cand, "--id", "declared-build", "--evidence", "synthetic fixture", "--agent-working-set-mib", "100", "--image-mib", "50", "--declared-build-memory-mib", "1024", "--out", outP}
	if rc := profilePromoteCmd(args, &out, &errw); rc != 0 {
		t.Fatalf("%d %s", rc, errw.String())
	}
	b, e := os.ReadFile(outP)
	if e != nil {
		t.Fatal(e)
	}
	var p capacity.Profile
	if json.Unmarshal(b, &p) != nil {
		t.Fatal("bad JSON")
	}
	if p.BuildPeakMiB != 1024 || !strings.Contains(strings.Join(p.Limits, " "), "OPERATOR-DECLARED") {
		t.Fatal("must preserve declaration provenance")
	}
}
