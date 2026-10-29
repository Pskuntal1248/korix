package admission

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

func scoredFixture(t *testing.T, dir string, s *scenario.Scenario, scenarioRoot string, measuredAt string, exclusive bool) string {
	t.Helper()
	appSHA, e := scenario.AppDigest(s.App)
	if e != nil {
		t.Fatal(e)
	}
	wSHA, e := scenario.WorkloadDigest(s.Workload)
	if e != nil {
		t.Fatal(e)
	}
	var inputs []string
	inputRoot := scenarioRoot
	if s.App.Source != nil {
		inputs = s.App.Source.Inputs
		if s.App.Build != nil {
			inputRoot = filepath.Join(scenarioRoot, s.App.Build.Context)
		}
	}
	inSHA, e := scenario.InputsDigest(inputRoot, inputs)
	if e != nil {
		t.Fatal(e)
	}
	host := capacity.HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, MemTotalMiB: 8192, DesktopVM: false, DockerDaemon: true, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"}
	prof := capacity.Profile{
		APIVersion: capacity.Version, ID: "p1", MeasuredEvidence: "test host, docker 27, run artifact t",
		MeasuredAt: measuredAt, AppSHA256: appSHA, WorkloadSHA256: wSHA, InputsSHA256: inSHA, Host: host,
		Services:           []capacity.ServiceMeasure{{ID: "app", IdleWorkingSetMiB: 10, LoadWorkingSetMiB: 20, PeakWorkingSetMiB: 30, CPUP95: 10}},
		AgentWorkingSetMiB: 100, BuildPeakMiB: 200, ImageMiB: 50,
	}
	pb, _ := json.Marshal(prof)
	if e = os.WriteFile(filepath.Join(dir, "profile.json"), pb, 0o600); e != nil {
		t.Fatal(e)
	}
	pol := application.Policy{
		PerService:        application.Resources{MemoryMiB: 1024, CPU: 2, PIDs: 256, TmpfsMiB: 128},
		Total:             application.Resources{MemoryMiB: 2048, CPU: 4, PIDs: 512, TmpfsMiB: 256},
		Defaults:          application.Resources{MemoryMiB: 256, CPU: 1, PIDs: 128, TmpfsMiB: 64},
		TrustedLocalBuild: true,
		Scored:            &application.ScoredPolicy{MeasuredProfile: "profile.json", Headroom: 2, ExclusiveExperiment: exclusive, MaxProfileAgeHours: 24},
	}
	b, e := json.Marshal(pol)
	if e != nil {
		t.Fatal(e)
	}
	pp := filepath.Join(dir, "policy.json")
	if e = os.WriteFile(pp, b, 0o600); e != nil {
		t.Fatal(e)
	}
	return pp
}

func stubProbe(t *testing.T) {
	t.Helper()
	old := ProbeHost
	ProbeHost = func() capacity.Host {
		return capacity.Host{Docker: &capacity.Docker{MemoryMiB: 8192, InUseMiB: 0, DataRootFreeMiB: 40960, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"}}
	}
	t.Cleanup(func() { ProbeHost = old })
}

func TestScoredGateAdmitsBoundFreshFit(t *testing.T) {
	stubProbe(t)
	root, _ := filepath.Abs("../..")
	s, e := scenario.Load(filepath.Join(root, "test/multiservice/cpu-quota-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	pp := scoredFixture(t, dir, s, root, time.Now().UTC().Format(time.RFC3339), true)
	if _, e = Compile(s, root, pp); e != nil {
		t.Fatalf("bound fresh fitting profile must admit: %v", e)
	}
}

// A single-app scored run under an exclusive declaration is admitted only
// with the measured hard caps attached for the run path to enforce.
func TestScoredGateSingleExclusiveAdmitsWithCaps(t *testing.T) {
	stubProbe(t)
	root, _ := filepath.Abs("../..")
	single, e := scenario.Load(filepath.Join(root, "test/agent-e2e/scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	singleRoot := filepath.Join(root, "test", "agent-e2e")
	dir := t.TempDir()
	pp := scoredFixture(t, dir, single, singleRoot, time.Now().UTC().Format(time.RFC3339), true)
	p, e := Compile(single, singleRoot, pp)
	if e != nil {
		t.Fatal("bound fresh fit with exclusive declaration must admit:", e)
	}
	if p.Scored == nil || p.Scored.AppMiB != 60 || p.Scored.AgentMiB != 200 {
		t.Fatalf("enforcement caps missing or wrong: %+v", p.Scored)
	}
}

func TestScoredGateRefuses(t *testing.T) {
	stubProbe(t)
	root, _ := filepath.Abs("../..")
	graph, e := scenario.Load(filepath.Join(root, "test/multiservice/cpu-quota-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	single, e := scenario.Load(filepath.Join(root, "test/agent-e2e/scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	singleRoot := filepath.Join(root, "test", "agent-e2e")
	fresh := time.Now().UTC().Format(time.RFC3339)
	stale := time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
	cases := []struct {
		name    string
		scen    *scenario.Scenario
		sroot   string
		mutate  func(dir string)
		at      string
		excl    bool
		wantErr string
	}{
		{"stale", graph, root, nil, stale, true, "stale"},
		{"single-pressure-unresolved", single, singleRoot, nil, fresh, false, "pressure"},
		{"mismatched-app", graph, root, func(dir string) {
			p := filepath.Join(dir, "profile.json")
			var prof capacity.Profile
			b, _ := os.ReadFile(p)
			_ = json.Unmarshal(b, &prof)
			prof.AppSHA256 = strings.Repeat("0", 64)
			b, _ = json.Marshal(prof)
			_ = os.WriteFile(p, b, 0o600)
		}, fresh, true, "app setup does not match"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			pp := scoredFixture(t, dir, tc.scen, tc.sroot, tc.at, tc.excl)
			if tc.mutate != nil {
				tc.mutate(dir)
			}
			if _, e = Compile(tc.scen, tc.sroot, pp); e == nil || !strings.Contains(e.Error(), tc.wantErr) {
				t.Fatalf("want refusal containing %q, got %v", tc.wantErr, e)
			}
		})
	}
}
