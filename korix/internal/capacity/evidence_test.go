package capacity

import (
	"strings"
	"testing"
	"time"
)

func TestDiskEvidenceFreshnessHostBindingAndExclusiveFit(t *testing.T) {
	h := Host{Docker: &Docker{DaemonID: "fixture-daemon", MemoryMiB: 3920, InUseMiB: 100, DataRootFreeMiB: -1, ServerVersion: "28.3.2", OSType: "linux", DataRoot: "/var/lib/docker", DesktopVM: true}}
	now := time.Now()
	e := DiskEvidence{Version: "korix/disk-observation-v1", ObservedAt: now, Host: Fingerprint(h), FreeMiB: 8192, ImageID: "sha256:" + strings.Repeat("a", 64), CleanupVerified: true}
	bound, err := BindDiskEvidence(h, e, now)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := AdmitExclusiveMeasurement(bound, Envelope{MemoryMiB: 1024, DiskMiB: 2048}, true)
	if !d.Fit {
		t.Fatalf("explicit policy+evidence route failed %+v", d)
	}
	d, _ = AdmitExclusiveMeasurement(bound, Envelope{MemoryMiB: 1024, DiskMiB: 2048}, false)
	if d.Fit {
		t.Fatal("must not assume exclusivity")
	}
	if _, err := BindDiskEvidence(h, e, now.Add(61*time.Second)); err == nil {
		t.Fatal("stale must refuse")
	}
	e.Host.DataRoot = "/different"
	if _, err := BindDiskEvidence(h, e, now); err == nil {
		t.Fatal("different daemon root must refuse")
	}
	if h.Docker.DataRootFreeMiB != -1 {
		t.Fatal("binding must not mutate original probe")
	}
}
