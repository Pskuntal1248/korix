package capacity

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func validProfile() Profile {
	return Profile{
		APIVersion: Version, ID: "p1", MeasuredEvidence: "test", MeasuredAt: time.Now().UTC().Format(time.RFC3339),
		AppSHA256: strings.Repeat("a", 64), WorkloadSHA256: strings.Repeat("b", 64), InputsSHA256: strings.Repeat("c", 64),
		Host:               HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, MemTotalMiB: 8192, DockerDaemon: true, ServerVersion: "27.0.0", OSType: "linux", DataRoot: "/var/lib/docker"},
		Services:           []ServiceMeasure{{ID: "app", IdleWorkingSetMiB: 1, LoadWorkingSetMiB: 2, PeakWorkingSetMiB: 3, CPUP95: 1}},
		AgentWorkingSetMiB: 10, BuildPeakMiB: 20, ImageMiB: 5,
	}
}

func TestValidateMeasured(t *testing.T) {
	if e := ValidateMeasured(validProfile()); e != nil {
		t.Fatal("complete profile must pass:", e)
	}
	cases := []struct {
		name string
		mut  func(*Profile)
	}{
		{"no-binding", func(p *Profile) { p.AppSHA256 = "" }},
		{"no-timestamp", func(p *Profile) { p.MeasuredAt = "" }},
		{"unknown-service-field", func(p *Profile) { p.Services[0].LoadWorkingSetMiB = -1 }},
		{"no-services", func(p *Profile) { p.Services = nil }},
		{"unprobed-host", func(p *Profile) { p.Host.DockerDaemon = false }},
		{"no-image", func(p *Profile) { p.ImageMiB = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := validProfile()
			tc.mut(&p)
			if e := ValidateMeasured(p); e == nil {
				t.Fatal("must refuse")
			}
		})
	}
}
