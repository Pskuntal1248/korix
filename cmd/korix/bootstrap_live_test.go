//go:build dockerlive

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Real Docker + the production assess -> bootstrap path against the bundled
// Flaskr source. No model, no key, no paid requests. This is the first run
// that can produce a REAL measured profile candidate; until it runs on
// operator hardware, every measured-profile claim stays unvalidated.
func TestLiveBootstrapBaselineCLI(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("Docker CLI required; test not verified")
	}
	if out, err := exec.Command("docker", "info").CombinedOutput(); err != nil {
		t.Fatalf("Docker daemon required: %v %s", err, out)
	}

	// The reviewed Flaskr experiment profile (the same one the paid gate uses)
	// declares the writable /tmp the app needs under the read-only root; the
	// bare assess proposal does not, and Flaskr then fails at startup with
	// "unable to open database file". Measure through the profile route so the
	// measured setup is exactly what the scored gate later digests.
	project := filepath.Join("..", "..", "test", "flaskr-model")
	profile, perr := yaml.Marshal(emittedFlaskrProfile(t, project))
	if perr != nil {
		t.Fatal(perr)
	}
	sum := sha256.Sum256(profile)
	profileDigest := hex.EncodeToString(sum[:])
	profilePath := filepath.Join(t.TempDir(), "experiment.yaml")
	if err := os.WriteFile(profilePath, profile, 0o600); err != nil {
		t.Fatal(err)
	}

	// On Docker Desktop the VM disk and memory pressure cannot be observed, so
	// production bootstrap refuses to claim host fit unless the operator supplies
	// fresh disk evidence and declares the experiment exclusive (see
	// TestBootstrapRealAdmissionRefusesDesktopUnknownsBeforeBackend). Follow that
	// same route: one real, bounded, no-pull read-only probe through the
	// production capacity-probe command. It needs an image that is ALREADY local;
	// busybox:1.36 is the base of the docker-smoke fixture the earlier live tests
	// build, so it is present after them.
	const probeImage = "busybox:1.36"
	idOut, err := exec.Command("docker", "image", "inspect", "--format", "{{.Id}}", probeImage).Output()
	imageID := strings.TrimSpace(string(idOut))
	if err != nil || !strings.HasPrefix(imageID, "sha256:") {
		t.Fatalf("local %s required for the no-pull disk probe (run the dockerbackend live tests first, or pull it); test not verified", probeImage)
	}
	root := t.TempDir()
	evidence := filepath.Join(root, "disk-observation.json")
	var po, pe strings.Builder
	if rc := capacityProbeCmd([]string{"--confirm-readonly-helper", "--local-image-id", imageID, "--out", evidence}, &po, &pe); rc != 0 {
		t.Fatalf("disk probe failed: %d %s", rc, pe.String())
	}
	out := filepath.Join(root, "result")
	rc, rep := bootstrapOut(t, []string{
		"--project", project,
		"--experiment-profile", profilePath,
		"--confirmed-profile-digest", profileDigest,
		"--envelope-memory-mib", "1024",
		"--envelope-disk-mib", "2048",
		"--capacity-evidence", evidence,
		"--exclusive-experiment",
		"--accept-build-resource-limits",
		"--out", out,
	})
	if rc != 0 {
		t.Fatalf("live baseline must pass with a healthy Flaskr, got %d (refused=%v); result evidence: %s", rc, rep["refused"], out)
	}
	traffic, ok := rep["baseline_traffic"].(map[string]any)
	if !ok || traffic["verified"] != true || traffic["samples"].(float64) < 2 {
		t.Fatalf("load window must carry exercised, verified business traffic: %v", rep["baseline_traffic"])
	}
	cand, ok := rep["measured_profile_candidate"].(map[string]any)
	if !ok || cand["sample_count"].(float64) == 0 {
		t.Fatalf("a live run must record real docker stats samples: %v", rep["measured_profile_candidate"])
	}
	services, ok := cand["services"].([]any)
	if !ok || len(services) == 0 {
		t.Fatal("measured candidate must name the observed services")
	}
	if leftovers, _ := rep["leftovers"].([]any); len(leftovers) != 0 {
		t.Fatalf("run-labeled cleanup must leave nothing: %v", rep["leftovers"])
	}
}
