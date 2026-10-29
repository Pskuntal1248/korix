//go:build dockerlive

package main

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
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

	app := filepath.Join("..", "..", "test", "flaskr-model", "app")
	var ao, ae strings.Builder
	// Open blocking questions (port) exit 3 after printing the report.
	if rc := assessCmd([]string{app}, &ao, &ae); rc != 0 && rc != 3 {
		t.Fatalf("assess failed: %d %s", rc, ae.String())
	}
	var arep struct {
		ProposalDigest string `json:"proposal_digest"`
	}
	if err := json.Unmarshal([]byte(ao.String()), &arep); err != nil || arep.ProposalDigest == "" {
		t.Fatalf("assess must print the canonical proposal digest: %v", err)
	}

	out := t.TempDir()
	rc, rep := bootstrapOut(t, []string{
		"--project", app,
		"--context", ".",
		"--name", "live-bootstrap",
		"--confirmed-digest", arep.ProposalDigest,
		"--port", "8080",
		"--readiness-path", "/",
		"--business-path", "/",
		"--envelope-memory-mib", "1024",
		"--envelope-disk-mib", "2048",
		"--out", out,
	})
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
