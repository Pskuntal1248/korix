package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/Pskuntal1248/korix/internal/capacity"
)

// probeHostLive is the host probe seam; tests override it.
var probeHostLive = capacity.ProbeLive

// profilePromoteCmd turns one real bootstrap measurement artifact into a
// measured capacity.Profile for scored admission. Fail-closed: every service
// measure must be complete (unknowns are never promoted), the candidate must
// carry its app/workload binding digests and measurement timestamp, the host
// is probed live, and footprints the run cannot measure (agent, image) are
// explicit operator-declared bounds recorded as declared, not measured. The
// output refuses to overwrite an existing profile: measurements are evidence.
func profilePromoteCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("profile-promote", flag.ContinueOnError)
	fs.SetOutput(errw)
	diskEvidence := fs.String("capacity-evidence", "", "fresh explicit disk capability artifact; never runs helper automatically")
	candidate := fs.String("candidate", "", "bootstrap.json from a real measurement run (required)")
	id := fs.String("id", "", "operator-chosen profile id (required)")
	evidence := fs.String("evidence", "", "operator evidence note: machine, OS, Docker version, run artifact (required)")
	declaredBuild := fs.Int64("declared-build-memory-mib", 0, "explicit conservative allowance only when builder peak is unobserved; recorded as DECLARED, never measured or aggregate-enforced")
	agentMiB := fs.Int64("agent-working-set-mib", 0, "operator-declared agent working-set bound in MiB (required; a baseline run has no agent to measure)")
	imageMiB := fs.Int64("image-mib", 0, "operator-declared image size in MiB (required; declared, not measured)")
	outPath := fs.String("out", "", "profile JSON output path; must not exist (required)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *candidate == "" || *id == "" || *evidence == "" || *agentMiB <= 0 || *imageMiB <= 0 || *outPath == "" {
		fmt.Fprintln(errw, "usage: korix profile-promote --candidate bootstrap.json --id ID --evidence TEXT --agent-working-set-mib N --image-mib N --out FILE")
		return 2
	}
	raw, err := os.ReadFile(*candidate)
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	var rep struct {
		CleanupVerified bool                     `json:"cleanup_verified"`
		MeasurementHost capacity.HostFingerprint `json:"measurement_host"`
		Executed        bool                     `json:"executed"`
		RunExitCode     int                      `json:"run_exit_code"`
		AppSHA256       string                   `json:"app_sha256"`
		WorkloadSHA256  string                   `json:"workload_sha256"`
		InputsSHA256    string                   `json:"inputs_sha256"`
		MeasuredAt      string                   `json:"measured_at"`
		Traffic         *struct {
			Samples  int  `json:"samples"`
			Requests int  `json:"requests"`
			Failed   int  `json:"failed"`
			Verified bool `json:"verified"`
		} `json:"baseline_traffic"`
		Candidate struct {
			Services  []capacity.ServiceMeasure `json:"services"`
			BuildPeak *int64                    `json:"build_peak_mib"`
			Samples   int                       `json:"sample_count"`
		} `json:"measured_profile_candidate"`
	}
	if err = json.Unmarshal(raw, &rep); err != nil {
		fmt.Fprintln(errw, "candidate unreadable: ", err)
		return 3
	}
	if !rep.Executed || rep.RunExitCode != 0 || !rep.CleanupVerified {
		fmt.Fprintln(errw, "candidate is not a passed measurement run; nothing to promote")
		return 3
	}
	// Provenance: only a run whose business traffic actually exercised the
	// app and verified is measurement evidence; simulated, failed or
	// traffic-less candidates are never promoted.
	if rep.Traffic == nil || !rep.Traffic.Verified || rep.Traffic.Failed != 0 || rep.Traffic.Requests <= 0 {
		fmt.Fprintln(errw, "candidate has no verified exercised business traffic; not measurement evidence")
		return 3
	}
	if t, e := time.Parse(time.RFC3339, rep.MeasuredAt); e != nil || t.IsZero() {
		fmt.Fprintln(errw, "candidate has no measurement timestamp; re-run a current bootstrap")
		return 3
	}
	buildMiB := int64(-1)
	if rep.Candidate.BuildPeak != nil {
		buildMiB = *rep.Candidate.BuildPeak
	}
	buildDeclared := false
	if buildMiB < 0 {
		if *declaredBuild <= 0 {
			fmt.Fprintln(errw, "build-window memory unmeasured; requires explicit --declared-build-memory-mib allowance or real measurement, never zero")
			return 3
		}
		buildMiB = *declaredBuild
		buildDeclared = true
	} else if *declaredBuild != 0 {
		fmt.Fprintln(errw, "build evidence already observed; do not override it with a declaration")
		return 3
	}
	prof := capacity.Profile{
		APIVersion:         capacity.Version,
		ID:                 *id,
		MeasuredEvidence:   *evidence,
		MeasuredAt:         rep.MeasuredAt,
		AppSHA256:          rep.AppSHA256,
		WorkloadSHA256:     rep.WorkloadSHA256,
		InputsSHA256:       rep.InputsSHA256,
		Services:           rep.Candidate.Services,
		AgentWorkingSetMiB: *agentMiB,
		BuildPeakMiB:       buildMiB,
		ImageMiB:           *imageMiB,
		Limits: []string{
			"agent working set and image size are operator-declared bounds, not measurements",
			"a baseline measurement has no agent and no fault; scored admission binds app setup, workload, host and freshness, nothing more",
		},
	}
	if buildDeclared {
		prof.Limits = append(prof.Limits, "build memory allowance is OPERATOR-DECLARED because BuildKit peak was unobserved; not a measured build peak or enforced aggregate build quota")
	}
	if rep.Candidate.Samples <= 0 {
		fmt.Fprintln(errw, "candidate recorded no samples; unknowns are never promoted")
		return 3
	}
	h := probeHostLive()
	if *diskEvidence != "" {
		var e error
		h, e = capacity.ReadDiskEvidence(h, *diskEvidence)
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
	}
	if rep.MeasurementHost != capacity.Fingerprint(h) {
		fmt.Fprintln(errw, "measurement host differs from current host; remeasure here")
		return 3
	}
	prof.Host = capacity.HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, DockerDaemon: h.Docker != nil}
	if h.Docker == nil {
		fmt.Fprintln(errw, "host probe failed: Docker daemon unreachable; promotion needs a live measurement host")
		return 3
	}
	prof.Host.DaemonID = h.Docker.DaemonID
	prof.Host.MemTotalMiB = h.Docker.MemoryMiB
	prof.Host.DesktopVM = h.Docker.DesktopVM
	prof.Host.ServerVersion = h.Docker.ServerVersion
	prof.Host.OSType = h.Docker.OSType
	prof.Host.DataRoot = h.Docker.DataRoot
	if err = capacity.ValidateMeasured(prof); err != nil {
		fmt.Fprintln(errw, "candidate incomplete: ", err)
		return 3
	}
	b, err := json.MarshalIndent(prof, "", "  ")
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	f, err := os.OpenFile(*outPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintln(errw, "output must be a new file: ", err)
		return 3
	}
	defer f.Close()
	if _, err = f.Write(b); err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	fmt.Fprintln(out, *outPath)
	return 0
}
