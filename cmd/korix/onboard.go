package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"go.yaml.in/yaml/v3"
	"io"
)

func onboardCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("onboard", flag.ContinueOnError)
	fs.SetOutput(errw)
	root := fs.String("project", ".", "trusted local owned app")
	policy := fs.String("runtime-policy", "", "operator-selected resource/build policy")
	digest := fs.Bool("profile-digest", false, "print canonical non-model profile SHA256 after effect-free admission")
	emit := fs.Bool("scenario", false, "emit private admitted Scenario YAML instead of summary; never executes it")
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix onboard --project DIR [--runtime-policy FILE] [--scenario] profile.yaml")
		return 2
	}
	p, e := onboarding.Load(fs.Arg(0))
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	c, e := onboarding.Compile(p, *root, *policy)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	if *digest {
		if *emit {
			fmt.Fprintln(errw, "choose profile-digest or scenario")
			return 2
		}
		hash, e := modelProfileSHA(p)
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		fmt.Fprintln(out, hash)
		return 0
	}
	if *emit {
		b, e := yaml.Marshal(c.Scenario)
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		if _, e = out.Write(b); e != nil {
			return 3
		}
		return 0
	}
	primary := p.Primary
	if p.Single != nil {
		primary = "app"
	}
	v := map[string]any{"api_version": onboarding.Version, "runnable": c.Admission.Runnable, "runtime": c.Admission.Runtime, "executed": false, "incident": p.Incident.ID, "version": p.Incident.Version, "primary": primary, "checks": len(p.Checks), "preserve": len(p.Preserve), "missing_evidence": c.Admission.MissingEvidence, "limits": []string{"explicit app-specific inputs, not automatic general repository import", "no baseline, fault compatibility, Docker or model success proven", "checks, config and agent task withheld; --scenario emits private run input"}}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e = enc.Encode(v); e != nil {
		return 3
	}
	return 0
}
