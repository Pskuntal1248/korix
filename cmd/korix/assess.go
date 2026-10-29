package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
)

// assessReport joins the three non-executing stages of repo onboarding:
// inference proposal, schema hints and the resource-fit decision. It never
// builds, starts or measures an app: those are the live gate (Docker) that
// turns a confirmed proposal into a measured profile. A ready proposal, a
// successful build, a healthy business baseline and a resource fit are four
// separate claims; none of them implies any other.
type assessReport struct {
	Proposal repoinfer.Proposal `json:"proposal"`
	// ProposalDigest is the canonical digest `korix bootstrap
	// --confirmed-digest` requires; confirming it attests the owner reviewed
	// exactly this proposal.
	ProposalDigest string `json:"proposal_digest"`
	Resource       struct {
		Host     capacity.Host      `json:"host"`
		Decision *capacity.Decision `json:"decision,omitempty"`
		Note     string             `json:"note"`
	} `json:"resource"`
	Next []string `json:"next_steps"`
}

func assessCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("assess", flag.ContinueOnError)
	fs.SetOutput(errw)
	envelopeMem := fs.Int64("envelope-memory-mib", 0, "operator provisional envelope memory for an unmeasured app's measurement run")
	envelopeDisk := fs.Int64("envelope-disk-mib", 0, "operator provisional envelope disk")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix assess [--envelope-memory-mib N --envelope-disk-mib N] <project directory>")
		return 2
	}
	var rep assessReport
	p, err := repoinfer.Propose(context.Background(), fs.Arg(0))
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	rep.Proposal = p
	if d, derr := p.Digest(); derr == nil {
		rep.ProposalDigest = d
	}
	rep.Resource.Host = capacity.ProbeHost()
	rep.Resource.Note = "host probe only; the Docker daemon was not queried here. Build, baseline and measurement are the separate live gate on a Docker machine and have NOT run."
	if *envelopeMem > 0 || *envelopeDisk > 0 {
		d, e := capacity.AdmitMeasurement(capacity.Host{}, capacity.Envelope{MemoryMiB: *envelopeMem, DiskMiB: *envelopeDisk})
		if e != nil {
			rep.Resource.Note = "envelope invalid: " + e.Error()
		} else {
			d.Evidence = append(d.Evidence, "daemon unreachable from this assessment; envelope recorded, fit undecided")
			rep.Resource.Decision = &d
		}
	}
	if !p.Ready {
		rep.Next = []string{"answer the blocking questions in proposal.questions"}
	} else {
		rep.Next = []string{
			"owner reviews and confirms the proposal; confirmed choices become a source-preparation spec (korix source-plan), whose digest is reviewed before any build",
			"on a Docker machine: build, start, readiness and a real business operation (live gate) - a successful run there produces the measured resource profile candidate",
			"scored runs then pass capacity admission against the measured profile under an explicit operator policy",
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(rep); err != nil {
		return 3
	}
	if !p.Ready {
		return 3
	}
	return 0
}
