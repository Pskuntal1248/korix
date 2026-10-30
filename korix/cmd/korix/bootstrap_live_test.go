//go:build dockerlive

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"go.yaml.in/yaml/v3"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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

	capacityFlags, err := liveBootstrapCapacityOptions(os.Getenv)
	if err != nil {
		t.Fatalf("live bootstrap not authorized/prepared: %v; no capacity helper or baseline executed", err)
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

	out := t.TempDir()
	flags := []string{
		"--project", project,
		"--experiment-profile", profilePath,
		"--confirmed-profile-digest", profileDigest,
		"--envelope-memory-mib", "1024",
		"--envelope-disk-mib", "2048",
		"--out", out,
	}
	flags = append(flags, capacityFlags...)
	rc, rep := bootstrapOut(t, flags)
	if rc != 0 {
		t.Fatalf("live baseline must pass with a healthy Flaskr, got %d (%v)", rc, rep["refused"])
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
