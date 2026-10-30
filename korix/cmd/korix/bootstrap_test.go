package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/capacity"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

type fakeProbe struct {
	samples   []dockercli.StatsSample
	leftovers []string
	calls     int
}

func (f *fakeProbe) Sample(context.Context, string) ([]dockercli.StatsSample, error) {
	f.calls++
	return f.samples, nil
}
func (f *fakeProbe) Leftovers(context.Context, string) ([]string, error) { return f.leftovers, nil }

// shortBaseline keeps the production scenario shape but shrinks the bounded
// phase windows so unit tests do not sit through the real baseline window.
func shortBaseline(t *testing.T) {
	t.Helper()
	old := newBaselineScenario
	newBaselineScenario = func(p repoinfer.Proposal, a repoinfer.BaselineAnswers) (scenario.Scenario, error) {
		s, err := p.BaselineScenario(a)
		s.Limits.Setup.Duration = 5 * time.Second
		// Must exceed the declared workload repeat (2 samples at 1s).
		s.Limits.Grade.Duration = 4 * time.Second
		s.Limits.Teardown.Duration = 2 * time.Second
		return s, err
	}
	t.Cleanup(func() { newBaselineScenario = old })
}

func stubAdmit(t *testing.T) {
	t.Helper()
	old := admitMeasurement
	oldProbe := probeBootstrapHost
	probeBootstrapHost = func() capacity.Host { return capacity.Host{} }
	t.Cleanup(func() { probeBootstrapHost = oldProbe })
	admitMeasurement = func(h capacity.Host, e capacity.Envelope) (capacity.Decision, error) {
		return capacity.Decision{Fit: true, Evidence: []string{"stubbed admission in unit test"}}, nil
	}
	t.Cleanup(func() { admitMeasurement = old })
}

func useFakeProbe(t *testing.T, f *fakeProbe) {
	t.Helper()
	oldP, oldI := newDockerProbe, sampleInterval
	newDockerProbe = func() dockerProbe { return f }
	sampleInterval = time.Millisecond
	t.Cleanup(func() { newDockerProbe, sampleInterval = oldP, oldI })
}

func flaskrProposal(t *testing.T) (repoinfer.Proposal, string) {
	t.Helper()
	app := filepath.Join("..", "..", "test", "flaskr-model", "app")
	p, err := repoinfer.Propose(context.Background(), app)
	if err != nil {
		t.Fatal(err)
	}
	d, err := p.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return p, d
}

func bootstrapOut(t *testing.T, args []string) (int, map[string]any) {
	t.Helper()
	var out, errw strings.Builder
	rc := bootstrapCmd(args, &out, &errw)
	var rep map[string]any
	if out.Len() > 0 {
		if err := json.Unmarshal([]byte(out.String()[:strings.LastIndex(out.String(), "}")+1]), &rep); err != nil {
			t.Fatalf("output not JSON: %v\n%s", err, out.String())
		}
	}
	return rc, rep
}

func bootstrapArgs(digest string) []string {
	return []string{
		"--project", filepath.Join("..", "..", "test", "flaskr-model", "app"),
		"--context", ".",
		"--confirmed-digest", digest,
		"--port", "8080",
		"--readiness-path", "/",
		"--business-path", "/",
		"--envelope-memory-mib", "64",
		"--envelope-disk-mib", "64",
	}
}

func TestBootstrapRefusesDigestMismatch(t *testing.T) {
	_, d := flaskrProposal(t)
	wrong := "0" + d[1:]
	rc, rep := bootstrapOut(t, bootstrapArgs(wrong))
	if rc != 2 {
		t.Fatalf("digest mismatch must exit 2, got %d", rc)
	}
	if rep["executed"] != false {
		t.Fatal("mismatched digest must not execute")
	}
	if rep["proposal_digest"] != d {
		t.Fatal("output must carry the current proposal digest")
	}
	if !strings.Contains(rep["refused"].(string), "digest") {
		t.Fatalf("refusal must name the digest: %v", rep["refused"])
	}
}

func TestBootstrapRefusesMissingRequiredFlags(t *testing.T) {
	_, d := flaskrProposal(t)
	var out, errw strings.Builder
	rc := bootstrapCmd([]string{"--confirmed-digest", d}, &out, &errw)
	if rc != 2 {
		t.Fatalf("missing business path/envelope must exit 2, got %d", rc)
	}
	if out.Len() != 0 {
		t.Fatal("a usage refusal must not print an execution report")
	}
}

func TestBaselineScenarioMapping(t *testing.T) {
	p, _ := flaskrProposal(t)
	s, err := p.BaselineScenario(repoinfer.BaselineAnswers{
		Context: "app", Name: "flaskr-baseline", Port: 8080,
		ReadinessPath: "/", BusinessPath: "/",
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.Mode != "baseline" {
		t.Fatalf("baseline scenario must use baseline mode, got %q", s.Mode)
	}
	if len(s.Faults) != 0 || s.Agent != nil {
		t.Fatal("baseline injects no fault and runs no agent")
	}
	if s.App.Build == nil || s.App.Build.Context != "app" || s.App.Build.Port != 8080 {
		t.Fatalf("build mapping wrong: %+v", s.App.Build)
	}
	if s.App.Health.Path != "/" {
		t.Fatalf("health mapping wrong: %+v", s.App.Health)
	}
	if len(s.Checks) != 1 || s.Checks[0].Path != "/" || s.Checks[0].Status != 200 {
		t.Fatalf("exactly one business check required: %+v", s.Checks)
	}
	if s.Limits.Setup.Duration <= 0 || s.Limits.Grade.Duration <= 0 {
		t.Fatal("baseline phases must be bounded")
	}
	if s.App.Source != nil {
		t.Fatal("baseline runs no agent and must not configure source repair")
	}
	if s.Workload == nil || !s.Workload.DuringRepair || len(s.Workload.Checks) != 1 || s.Workload.Checks[0] != "baseline-business" {
		t.Fatalf("baseline must span its business check as bounded traffic: %+v", s.Workload)
	}
}

func TestBaselineScenarioRefusesMissingBusinessPath(t *testing.T) {
	p, _ := flaskrProposal(t)
	if _, err := p.BaselineScenario(repoinfer.BaselineAnswers{
		Context: "app", Name: "x", Port: 8080, ReadinessPath: "/",
	}); err == nil || !strings.Contains(err.Error(), "business path") {
		t.Fatalf("business path is operator-required, got %v", err)
	}
}

func TestBootstrapExecutesThroughSharedEngine(t *testing.T) {
	_, d := flaskrProposal(t)
	f := &fakeBackend{}
	useFake(t, f)
	stubAdmit(t)
	shortBaseline(t)
	probe := &fakeProbe{samples: []dockercli.StatsSample{{Name: "app", MemBytes: 40 << 20, CPUPct: 1.5}}}
	useFakeProbe(t, probe)
	out := t.TempDir()
	rc, rep := bootstrapOut(t, append(bootstrapArgs(d), "--out", out))
	if rc != 0 {
		t.Fatalf("fake-healthy baseline must exit 0, got %d (%v)", rc, rep["refused"])
	}
	if rep["executed"] != true {
		t.Fatal("a completed bootstrap reports executed:true")
	}
	if !f.tornDown.Load() {
		t.Fatal("teardown must run even on success")
	}
	traffic, ok := rep["baseline_traffic"].(map[string]any)
	if !ok {
		t.Fatalf("output must surface the exercised-traffic evidence: %v", rep)
	}
	if traffic["samples"].(float64) < 1 || traffic["verified"] != true {
		t.Fatalf("load window must carry exercised, verified business traffic: %v", traffic)
	}
	cand, ok := rep["measured_profile_candidate"].(map[string]any)
	if !ok {
		t.Fatalf("missing measured profile candidate: %v", rep)
	}
	if cand["sample_count"].(float64) == 0 {
		t.Fatal("sampler recorded no samples with a stubbed probe")
	}
	if !strings.Contains(cand["measurement_quality"].(string), "not an operator-stated workload") {
		t.Fatal("measurement quality must carry the load-window limit")
	}
	limits := rep["limits"].([]any)
	joined := ""
	for _, l := range limits {
		joined += l.(string)
	}
	if !strings.Contains(joined, "not a scored profile") || !strings.Contains(joined, "credential") {
		t.Fatalf("limits must carry scored-profile and credential exclusions: %v", limits)
	}
}

func TestBootstrapReportsLeftovers(t *testing.T) {
	_, d := flaskrProposal(t)
	f := &fakeBackend{}
	useFake(t, f)
	stubAdmit(t)
	shortBaseline(t)
	probe := &fakeProbe{leftovers: []string{"container: stray"}}
	useFakeProbe(t, probe)
	rc, rep := bootstrapOut(t, append(bootstrapArgs(d), "--out", t.TempDir()))
	if rc != 3 {
		t.Fatalf("leftovers must refuse, got %d (%v)", rc, rep["refused"])
	}
	left, ok := rep["leftovers"].([]any)
	if !ok || len(left) != 1 {
		t.Fatalf("leftovers must be reported: %v", rep["leftovers"])
	}
}

// The onboarding E2E joins through inference: the repo directory goes into
// korix assess, the owner-confirmed digest it prints is what bootstrap
// executes - no hand-written scenario or manual fixture wiring.
func TestAssessDigestJoinsBootstrap(t *testing.T) {
	f := &fakeBackend{}
	useFake(t, f)
	stubAdmit(t)
	shortBaseline(t)
	probe := &fakeProbe{samples: []dockercli.StatsSample{{Name: "app", MemBytes: 40 << 20, CPUPct: 1.5}}}
	useFakeProbe(t, probe)

	app := filepath.Join("..", "..", "test", "flaskr-model", "app")
	var ao, ae strings.Builder
	// A proposal with open blocking questions exits 3 after printing its
	// report; the digest is still the operator's confirmation anchor.
	if rc := assessCmd([]string{app}, &ao, &ae); rc != 0 && rc != 3 {
		t.Fatalf("assess failed: %d stderr=%q", rc, ae.String())
	}
	var arep struct {
		ProposalDigest string `json:"proposal_digest"`
	}
	if err := json.Unmarshal([]byte(ao.String()), &arep); err != nil || arep.ProposalDigest == "" {
		t.Fatalf("assess must print the canonical proposal digest: %v", err)
	}
	p, d := flaskrProposal(t)
	if arep.ProposalDigest != d {
		t.Fatal("assess digest must equal the canonical proposal digest")
	}
	if p.Ready {
		t.Fatal("flaskr inference must leave the port question open; bootstrap answers it")
	}
	out := t.TempDir()
	rc, rep := bootstrapOut(t, append(bootstrapArgs(arep.ProposalDigest), "--out", out))
	if rc != 0 {
		t.Fatalf("bootstrap must execute through the shared engine with the assess digest, got %d (%v)", rc, rep["refused"])
	}
	if rep["proposal_digest"] != arep.ProposalDigest {
		t.Fatal("bootstrap output must echo the confirmed digest it executed")
	}
	if _, ok := rep["baseline_traffic"]; !ok {
		t.Fatal("executed bootstrap must surface exercised-traffic evidence")
	}
}

func (f *fakeBackend) SetMeasurementMemory(mib int64) error { return nil }
