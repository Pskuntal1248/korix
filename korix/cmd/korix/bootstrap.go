package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// dockerProbe is the live-Docker seam bootstrap uses for stats sampling and
// leftover detection. Tests replace it; production talks to the daemon
// through dockercli. Sampled numbers are docker stats working sets, never
// RSS.
type dockerProbe interface {
	Sample(ctx context.Context, runID string) ([]dockercli.StatsSample, error)
	Leftovers(ctx context.Context, runID string) ([]string, error)
}

type osDockerProbe struct{ x dockercli.Exec }

func (p osDockerProbe) Sample(ctx context.Context, runID string) ([]dockercli.StatsSample, error) {
	namesArgs, err := dockercli.PsNamesArgs(runID)
	if err != nil {
		return nil, err
	}
	out, err := p.x(ctx, namesArgs...)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, n := range strings.Split(out, "\n") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	sargs, err := dockercli.StatsArgs(names)
	if err != nil {
		return nil, err
	}
	sout, err := p.x(ctx, sargs...)
	if err != nil {
		return nil, err
	}
	var rows []dockercli.StatsSample
	for _, line := range strings.Split(sout, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		s, err := dockercli.ParseStatsLine(line)
		if err != nil {
			return nil, err
		}
		rows = append(rows, s)
	}
	return rows, nil
}

func (p osDockerProbe) Leftovers(ctx context.Context, runID string) ([]string, error) {
	return dockercli.Leftovers(ctx, p.x, runID)
}

// admitMeasurement is the capacity gate; tests stub it so no host or
// daemon state leaks into unit decisions.
var admitMeasurement = capacity.AdmitMeasurement

var probeBootstrapHost = capacity.ProbeLive
var observeBootstrapDisk = capacity.ObserveDisk
var bootstrapResourceRead capacity.CommandRunner = func(c context.Context, a ...string) ([]byte, error) {
	raw, e := dockercli.OSResourceRead(c, a...)
	return []byte(raw), e
}

// newBaselineScenario builds the measurement scenario; tests stub it to
// shrink the bounded phase windows.
var newBaselineScenario = func(p repoinfer.Proposal, a repoinfer.BaselineAnswers) (scenario.Scenario, error) {
	return p.BaselineScenario(a)
}

// sampleInterval is the stats poll cadence; tests shorten it.
var sampleInterval = time.Second

// newDockerProbe is the test seam for live-Docker sampling.
var newDockerProbe = func() dockerProbe {
	return osDockerProbe{x: dockercli.OSExecWithEnv(nil)}
}

type timedSample struct {
	capacity.Sample
}

// phaseTracker maps run ledger phases onto capacity sampling windows. Setup
// covers image build and start (build window); between setup end and grade
// start the app idles healthy (idle window); grading runs the business
// check (load window proxy). The load window here is baseline check traffic,
// not a stated workload - output carries that limit verbatim.
type phaseTracker struct {
	mu    sync.Mutex
	phase string
}

func (t *phaseTracker) observe(r ledger.Record) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case r.Event == "start":
		t.phase = r.Phase
	case r.Event == "end" && t.phase == r.Phase:
		t.phase = "after-" + r.Phase
	}
	return nil
}

func (t *phaseTracker) window() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.phase == "setup":
		return capacity.PhaseBuild
	case t.phase == "manifest" || t.phase == "observe" || t.phase == "grade":
		// The declared business traffic spans these phases; this is the
		// exercised load window, not a timed wait.
		return capacity.PhaseLoad
	case strings.HasPrefix(t.phase, "after-setup"):
		return capacity.PhaseIdle
	default:
		return capacity.PhaseIdle
	}
}

func bootstrapCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	fs.SetOutput(errw)
	project := fs.String("project", ".", "scenario root the confirmed build context is relative to")
	proposalDir := fs.String("proposal-dir", "", "directory the proposal was made from (default: --project); set it when the scored scenario root differs from the inferred app directory")
	contextDir := fs.String("context", ".", "build context path relative to the project root; operator decision")
	name := fs.String("name", "bootstrap", "operator-chosen baseline name")
	digest := fs.String("confirmed-digest", "", "canonical proposal digest the owner confirmed after reviewing korix assess output (required)")
	port := fs.Int("port", 0, "operator-confirmed container port when inference left it unresolved")
	readiness := fs.String("readiness-path", "", "operator-confirmed readiness path when inference left it unresolved")
	business := fs.String("business-path", "", "operator-confirmed route exercising the app's real stack (required unless --experiment-profile is given; never inferred)")
	expProfile := fs.String("experiment-profile", "", "emitted experiment profile YAML the measurement must bind; the measured app setup, source inputs and declared load window come from this exact profile")
	profileSHA := fs.String("confirmed-profile-digest", "", "SHA-256 of the emitted experiment profile file the owner reviewed (required with --experiment-profile)")
	bstatus := fs.Int("business-status", 200, "expected HTTP status on the business path")
	probeImage := fs.String("capacity-probe-image-id", "", "already-local operator-trusted df-capable immutable image; no pull")
	confirmProbe := fs.Bool("confirm-capacity-readonly-helper", false, "explicitly allow bounded helper read-only daemon-root mount and verified cleanup")
	diskEvidence := fs.String("capacity-evidence", "", "fresh explicit disk capability artifact (within60seconds)")
	exclusive := fs.Bool("exclusive-experiment", false, "declare no other workloads; app runtime RAM cap enforced")
	acceptBuild := fs.Bool("accept-build-resource-limits", false, "acknowledge build/pulls are duration-bounded but not aggregate RAM/disk-capped; disk is observed, not reserved")
	envMem := fs.Int64("envelope-memory-mib", 0, "operator provisional envelope memory for this measurement run (required)")
	envDisk := fs.Int64("envelope-disk-mib", 0, "operator provisional envelope disk (required)")
	outDir := fs.String("out", "", "directory for result.json, ledger.jsonl and bootstrap.json (default korix-results/<run id>)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		*project = fs.Arg(0)
	}
	if *expProfile == "" && (*digest == "" || *business == "") {
		fmt.Fprintln(errw, "usage: korix bootstrap --project DIR --confirmed-digest SHA --business-path PATH --envelope-memory-mib N --envelope-disk-mib N [--context DIR] [--port N] [--readiness-path PATH] [--name NAME] [--out DIR]")
		fmt.Fprintln(errw, "   or: korix bootstrap --project DIR --experiment-profile FILE --confirmed-profile-digest SHA --envelope-memory-mib N --envelope-disk-mib N [--name NAME] [--out DIR]")
		fmt.Fprintln(errw, "bootstrap executes a confirmed proposal or experiment profile on Docker to produce a measured profile candidate; it never infers the digest, the business route or the envelope")
		return 2
	}
	if *envMem < 6 || *envMem > 1<<20 || *envDisk <= 0 {
		fmt.Fprintln(errw, "an operator provisional envelope is required for the measurement run (--envelope-memory-mib, --envelope-disk-mib)")
		return 2
	}

	rep := map[string]any{"api_version": "korix/bootstrap-v1alpha1"}
	ctx := context.WithValue(context.Background(), measurementMemoryKey{}, *envMem)
	var s scenario.Scenario
	var appSHA, wSHA, inSHA string
	if *expProfile != "" {
		// Profile-driven measurement: the measured app setup, source inputs
		// and declared load window are exactly what the scored gate will
		// later digest from this profile, so the intended pipeline can
		// actually produce a compatible measured profile.
		if *profileSHA == "" {
			fmt.Fprintln(errw, "--confirmed-profile-digest is required with --experiment-profile")
			return 2
		}
		pb, err := os.ReadFile(*expProfile)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		sum := sha256.Sum256(pb)
		rep["profile_digest"] = hex.EncodeToString(sum[:])
		if *profileSHA != rep["profile_digest"] {
			rep["executed"] = false
			rep["refused"] = "confirmed profile digest does not match the emitted profile file; re-review the current profile"
			writeJSON(out, rep)
			return 2
		}
		op, err := onboarding.Parse(bytes.NewReader(pb))
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		var err2 error
		s, appSHA, wSHA, inSHA, err2 = experimentMeasurementScenario(op, *project, *name)
		if err2 != nil {
			rep["executed"] = false
			rep["refused"] = err2.Error()
			writeJSON(out, rep)
			return 3
		}
	} else {
		if *proposalDir == "" {
			*proposalDir = *project
		}
		p, err := repoinfer.Propose(ctx, *proposalDir)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		want, err := p.Digest()
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		rep["proposal_digest"] = want
		if *digest != want {
			rep["executed"] = false
			rep["refused"] = "confirmed digest does not match the current proposal; re-run korix assess and confirm the current digest"
			writeJSON(out, rep)
			return 2
		}
		// Readiness is enforced by BaselineScenario: every unresolved blocking
		// question without an operator answer is a refusal there, never a guess.
		s, err = newBaselineScenario(p, repoinfer.BaselineAnswers{
			Context: *contextDir, Name: *name, Port: *port,
			ReadinessPath: *readiness, BusinessPath: *business, BusinessStatus: *bstatus,
		})
		if err != nil {
			rep["executed"] = false
			rep["refused"] = err.Error()
			writeJSON(out, rep)
			return 3
		}
		// Bind the candidate to the exact app setup and load window measured, so
		// a later promotion can never attach the numbers to a different scenario.
		appSHA, err = scenario.AppDigest(s.App)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		wSHA, err = scenario.WorkloadDigest(s.Workload)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		inSHA, err = scenario.InputsDigest(*proposalDir, p.Files)
		if err != nil {
			rep["executed"] = false
			rep["refused"] = "declared source inputs unreadable: " + err.Error()
			writeJSON(out, rep)
			return 3
		}
	}
	rep["app_sha256"] = appSHA
	rep["workload_sha256"] = wSHA
	rep["inputs_sha256"] = inSHA

	host := probeBootstrapHost()
	if *probeImage != "" || *confirmProbe {
		if *probeImage == "" || !*confirmProbe || *diskEvidence != "" || !*exclusive || !*acceptBuild {
			fmt.Fprintln(errw, "inline capacity probe needs immutable local image, explicit readonly helper confirmation, exclusive experiment and accepted build limits; cannot mix capacity-evidence")
			return 3
		}
		if host.Docker == nil || host.Docker.DaemonID == "" {
			fmt.Fprintln(errw, "Docker identity unavailable for capacity probe")
			return 3
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		name := fmt.Sprintf("korix-capacity-%d", time.Now().UnixNano())
		free, probeErr := observeBootstrapDisk(ctx, bootstrapResourceRead, *probeImage, host.Docker.DataRoot, name)
		cancel()
		if probeErr != nil {
			fmt.Fprintln(errw, probeErr)
			return 3
		}
		observation := capacity.DiskEvidence{Version: "korix/disk-observation-v1", ObservedAt: time.Now().UTC(), Host: capacity.Fingerprint(host), FreeMiB: free, ImageID: *probeImage, CleanupVerified: true}
		// Re-probe admission usage and daemon identity after helper cleanup. Changing
		// the daemon invalidates the disk observation rather than borrowing old data.
		refreshed := probeBootstrapHost()
		var bindErr error
		host, bindErr = capacity.BindDiskEvidence(refreshed, observation, time.Now())
		if bindErr != nil {
			fmt.Fprintln(errw, bindErr)
			return 3
		}
		rep["capacity_disk_observation"] = observation
	}
	if *diskEvidence != "" {
		var bindErr error
		host, bindErr = capacity.ReadDiskEvidence(host, *diskEvidence)
		if bindErr != nil {
			fmt.Fprintln(errw, bindErr)
			return 3
		}
	}
	var decision capacity.Decision
	var err error
	if *exclusive && *acceptBuild {
		decision, err = capacity.AdmitExclusiveMeasurement(host, capacity.Envelope{MemoryMiB: *envMem, DiskMiB: *envDisk}, true)
	} else {
		decision, err = admitMeasurement(host, capacity.Envelope{MemoryMiB: *envMem, DiskMiB: *envDisk})
	}
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	rep["envelope"] = decision
	rep["enforcement_limits"] = []string{"envelope memory hard-caps only the app runtime container; builder/image pulls and daemon overhead are not capped", "disk envelope is a free-space requirement, not a reservation or quota; image/cache growth is not capped"}
	if len(decision.Shortfalls) > 0 || len(decision.Inconclusive) > 0 {
		rep["executed"] = false
		rep["refused"] = "host fit not established: shortfalls [" + strings.Join(decision.Shortfalls, "; ") + "] inconclusive [" + strings.Join(decision.Inconclusive, "; ") + "]"
		writeJSON(out, rep)
		return 3
	}

	if *outDir == "" {
		*outDir = filepath.Join("korix-results", newRunID())
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	scenPath := filepath.Join(*outDir, "bootstrap-scenario.yaml")
	sb, err := yaml.Marshal(s)
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	if err := os.WriteFile(scenPath, sb, 0o600); err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}

	tracker := &phaseTracker{phase: "setup"}
	probe := newDockerProbe()
	runID := newRunID()
	samples := []timedSample{}
	var smu sync.Mutex
	sctx, stopSample := context.WithCancel(ctx)
	var swg sync.WaitGroup
	swg.Add(1)
	go func() {
		defer swg.Done()
		t := time.NewTicker(sampleInterval)
		defer t.Stop()
		for {
			select {
			case <-sctx.Done():
				return
			case <-t.C:
				rows, err := probe.Sample(ctx, runID)
				if err != nil || len(rows) == 0 {
					continue
				}
				w := tracker.window()
				smu.Lock()
				for _, r := range rows {
					samples = append(samples, timedSample{capacity.Sample{Service: r.Name, Phase: w, WorkingSetBytes: r.MemBytes, CPUPercent: r.CPUPct}})
				}
				smu.Unlock()
			}
		}
	}()

	// Shared production execution core: same admission, backend selection,
	// runner, evidence files, and exit-code mapping as korix run. The YAML
	// load/validation layer is skipped because the baseline scenario is
	// constructed in-process under bootstrap's own validation (a bounded
	// measurement is not a fault experiment; the resilience-mode YAML rule
	// requiring a fault does not apply here by design).
	var runOut strings.Builder
	rc := runPreparedScenario(ctx, &s, *project, "", "", *outDir, &runOut, errw, runID, tracker.observe, "")
	if rc != 0 && runOut.Len() > 0 {
		// The engine reports the underlying failure cause in its summary
		// output; never swallow it - stderr and the evidence files are the
		// only places an operator can learn why a run was not scored.
		fmt.Fprint(errw, runOut.String())
	}
	stopSample()
	swg.Wait()

	leftovers, lerr := probe.Leftovers(ctx, runID)

	// Surface the exercised-traffic evidence from the shared run result.
	if raw, rerr := os.ReadFile(filepath.Join(*outDir, "result.json")); rerr == nil {
		var rr struct {
			DuringWorkload *struct {
				Samples  int  `json:"samples"`
				Requests int  `json:"requests"`
				Failed   int  `json:"failed"`
				Verified bool `json:"verified"`
			} `json:"during_workload"`
		}
		if json.Unmarshal(raw, &rr) == nil && rr.DuringWorkload != nil {
			rep["baseline_traffic"] = map[string]any{
				"samples": rr.DuringWorkload.Samples, "requests": rr.DuringWorkload.Requests,
				"failed": rr.DuringWorkload.Failed, "verified": rr.DuringWorkload.Verified,
				"note": "bounded 1/s read-only business traffic spanning manifest/observe/grade; the load window measures exercised traffic, not a timed wait",
			}
		}
	}

	smu.Lock()
	byService := map[string][]capacity.Sample{}
	for _, s0 := range samples {
		byService[s0.Service] = append(byService[s0.Service], s0.Sample)
	}
	smu.Unlock()
	measures := []capacity.ServiceMeasure{}
	for svc, ss := range byService {
		measures = append(measures, capacity.Aggregate(svc, ss))
	}
	sort.Slice(measures, func(i, j int) bool { return measures[i].ID < measures[j].ID })
	var all []capacity.Sample
	for _, s0 := range samples {
		all = append(all, s0.Sample)
	}

	rep["executed"] = true
	rep["run_exit_code"] = rc
	rep["baseline_checks"] = map[string]any{"passed_at_grading": rc == 0, "note": "exit 0 means the configured checks passed at grading; exit 1 is an app result; exit 3 means the run was not scored"}
	rep["measured_profile_candidate"] = map[string]any{
		"services":            measures,
		"build_peak_mib":      capacity.AggregateBuildPeak(all),
		"sample_count":        len(samples),
		"measurement_quality": "single bootstrap run; load window carries bounded spanning business-check traffic, not an operator-stated workload; working sets are docker stats values, not RSS; unknowns stay -1 and are never substituted",
	}
	rep["cleanup_verified"] = lerr == nil && len(leftovers) == 0
	if lerr != nil || len(leftovers) > 0 {
		rc = 3
		rep["run_exit_code"] = rc
	}
	rep["leftovers"] = leftovers
	if lerr != nil {
		rep["leftovers_error"] = lerr.Error()
	}
	rep["measured_at"] = time.Now().UTC().Format(time.RFC3339)
	rep["measurement_host"] = capacity.Fingerprint(host)
	rep["limits"] = []string{
		"a measured profile candidate is not a scored profile; scored runs additionally need capacity.AdmitScored under an operator policy",
		"credential exclusion: bootstrap never reads .env or secret-looking repository files; the model key mechanism of korix run is untouched and no agent ran",
		"cleanup used run-labeled resources only; nothing unlabeled was pruned",
	}
	if b, merr := json.MarshalIndent(rep, "", "  "); merr == nil {
		// The candidate artifact is promotion evidence; keep it with the run.
		_ = os.WriteFile(filepath.Join(*outDir, "bootstrap.json"), b, 0o600)
	}
	writeJSON(out, rep)
	return rc
}

// experimentMeasurementScenario builds the baseline measurement scenario
// whose app setup, declared load window and source-input digests are
// identical to the ones the scored admission gate computes from the same
// compiled experiment profile. Measurement strips the incident and agent
// (a baseline measures, it does not run experiments) but keeps the exact
// app, checks, workload and limits so the digests bind.
func experimentMeasurementScenario(p onboarding.Profile, root, name string) (scenario.Scenario, string, string, string, error) {
	var s scenario.Scenario
	sc, err := onboarding.Compile(p, root, "")
	if err != nil {
		return s, "", "", "", err
	}
	if sc.Scenario.Workload == nil {
		return s, "", "", "", errors.New("experiment profile declares no workload; re-emit it with the current emit path so the measured load window binds")
	}
	s = scenario.Scenario{
		APIVersion: scenario.APIVersion,
		Kind:       scenario.Kind,
		Metadata:   scenario.Metadata{Name: name, Description: "bootstrap baseline over the confirmed experiment app and declared load window; no fault, no agent"},
		Mode:       scenario.ModeBaseline,
		App:        sc.Scenario.App,
		Checks:     sc.Scenario.Checks,
		Workload:   sc.Scenario.Workload,
		Limits:     sc.Scenario.Limits,
	}
	appSHA, err := scenario.AppDigest(s.App)
	if err != nil {
		return s, "", "", "", err
	}
	wSHA, err := scenario.WorkloadDigest(s.Workload)
	if err != nil {
		return s, "", "", "", err
	}
	var inputs []string
	inputRoot := root
	if s.App.Source != nil {
		inputs = s.App.Source.Inputs
		if s.App.Build != nil {
			inputRoot = filepath.Join(root, s.App.Build.Context)
		}
	}
	inSHA, err := scenario.InputsDigest(inputRoot, inputs)
	if err != nil {
		return s, "", "", "", errors.New("declared source inputs unreadable: " + err.Error())
	}
	return s, appSHA, wSHA, inSHA, nil
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
