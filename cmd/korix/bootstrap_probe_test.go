package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBootstrapRealAdmissionRefusesDesktopUnknownsBeforeBackend(t *testing.T) {
	_, digest := flaskrProposal(t)
	old := probeBootstrapHost
	probeBootstrapHost = func() capacity.Host {
		return capacity.Host{Docker: &capacity.Docker{MemoryMiB: 3920, InUseMiB: 0, DataRootFreeMiB: -1, DesktopVM: true}}
	}
	defer func() { probeBootstrapHost = old }()
	// Do not replace admitMeasurement: this must exercise real admission, with
	// enough ceiling but unknown VM disk/pressure. No backend may be reached.
	rc, rep := bootstrapOut(t, bootstrapArgs(digest))
	if rc != 3 || rep["executed"] != false || !strings.Contains(rep["refused"].(string), "inconclusive") {
		t.Fatalf("must refuse %+v rc%d", rep, rc)
	}
}
func TestBootstrapExplicitFreshDesktopEvidenceJoinsRealAdmission(t *testing.T) {
	_, digest := flaskrProposal(t)
	h := capacity.ProbeLiveWith(context.Background(), capacity.Host{OS: "darwin"}, func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "info" {
			return []byte(`{"ID":"fixture-daemon","ServerVersion":"28.3.2","OSType":"linux","OperatingSystem":"Docker Desktop","MemTotal":4110417920,"NCPU":8,"DockerRootDir":"/var/lib/docker"}`), nil
		}
		return nil, nil
	})
	old := probeBootstrapHost
	probeBootstrapHost = func() capacity.Host { return h }
	defer func() { probeBootstrapHost = old }()
	root := t.TempDir()
	ep := filepath.Join(root, "disk.json")
	evidence := capacity.DiskEvidence{Version: "korix/disk-observation-v1", ObservedAt: time.Now(), Host: capacity.Fingerprint(h), FreeMiB: 8192, ImageID: "sha256:" + strings.Repeat("a", 64), CleanupVerified: true}
	raw, _ := json.Marshal(evidence)
	if e := os.WriteFile(ep, raw, 0600); e != nil {
		t.Fatal(e)
	}
	f := &fakeBackend{}
	useFake(t, f)
	shortBaseline(t)
	useFakeProbe(t, &fakeProbe{samples: []dockercli.StatsSample{{Name: "app", MemBytes: 40 << 20, CPUPct: 1}}})
	// Crucially, admitMeasurement is NOT replaced. Real live probe parsing,
	// evidence binding and explicit policy are what permit this simulated run.
	args := append(bootstrapArgs(digest), "--capacity-evidence", ep, "--exclusive-experiment", "--accept-build-resource-limits", "--out", filepath.Join(root, "result"))
	rc, rep := bootstrapOut(t, args)
	if rc != 0 || rep["executed"] != true || rep["cleanup_verified"] != true {
		t.Fatalf("route rc%d %+v", rc, rep)
	}
}
