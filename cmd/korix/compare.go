package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/comparison"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/plan"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
)

func compareCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(errw)
	project := fs.String("project", ".", "trusted local project")
	dir := fs.String("out", "", "new private comparison directory outside project")
	policy := fs.String("runtime-policy", "", "operator graph runtime policy")
	dry := fs.Bool("plan", false, "compile without side effects or key reads")
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix compare --plan|--out DIR [--project DIR] comparison.json")
		return 2
	}
	spec, e := comparison.Load(fs.Arg(0))
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	p, e := comparison.Compile(spec, filepath.Dir(fs.Arg(0)))
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	for _, c := range p.Cases {
		if c.Scenario.App.Compose != nil {
			if *policy == "" {
				fmt.Fprintln(errw, "graph comparison needs --runtime-policy")
				return 3
			}
			f, e := os.Open(*policy)
			if e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
			d := json.NewDecoder(io.LimitReader(f, 65537))
			d.DisallowUnknownFields()
			var rp application.Policy
			e = d.Decode(&rp)
			var extra any
			if e == nil && d.Decode(&extra) != io.EOF {
				e = errors.New("one runtime policy required")
			}
			f.Close()
			if e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
			if c.Scenario.Agent != nil && c.Scenario.Agent.Build != nil && !rp.TrustedLocalBuild {
				fmt.Fprintln(errw, "agent build requires explicit local-build trust")
				return 3
			}
			prepared, e := graphbackend.Prepare(*project, c.Scenario.App.Compose.File, rp)
			if e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
			primary := false
			for _, svc := range prepared.Application.Services {
				if svc.ID == c.Scenario.App.Compose.Service {
					primary = true
					if svc.Port != c.Scenario.App.Compose.Port {
						fmt.Fprintln(errw, "graph primary port mismatch")
						return 3
					}
				}
				if !strings.HasPrefix(svc.ReadinessPath, "/") || strings.HasPrefix(svc.ReadinessPath, "//") {
					fmt.Fprintln(errw, "graph needs independent per-service readiness")
					return 3
				}
			}
			if !primary {
				fmt.Fprintln(errw, "graph primary missing")
				return 3
			}
		}
		if c.Scenario.App.Data != nil {
			fmt.Fprintln(errw, "comparison generic data adapter unsupported")
			return 3
		}
		resolved, _, resolveErr := c.Scenario.ResolveIncident()
		if resolveErr != nil {
			fmt.Fprintln(errw, resolveErr)
			return 3
		}
		for _, f := range resolved.Faults {
			if (f.Type != scenario.FaultProcessKill && f.Type != scenario.FaultConfigFailure) || (f.Type == scenario.FaultConfigFailure && f.ConfigSource() != "env") || c.Scenario.App.Compose != nil && f.Type != scenario.FaultConfigFailure {
				fmt.Fprintln(errw, "comparison fault unsupported by selected runtime")
				return 3
			}
		}

		if e = c.Scenario.CheckPaths(*project); e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		if _, e = plan.Build(c.Scenario); e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		if !c.Control {
			if e = agentSupport(c.Scenario); e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
		}
	}
	if *dry {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if e = enc.Encode(p); e != nil {
			return 3
		}
		return 0
	}
	if p.ModelEnabled {
		fmt.Fprintln(errw, "model-enabled comparison disabled pending whole-comparison privacy/cost approval contract")
		return 3
	}
	if *dir == "" {
		fmt.Fprintln(errw, "--out new directory required")
		return 2
	}
	// Private generated scenarios and all evidence must stay outside the project,
	// so no future Docker COPY can accidentally send them into an app/agent image.
	proj, e := filepath.EvalSymlinks(*project)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	proj, e = filepath.Abs(proj)
	if e != nil {
		return 3
	}
	parent, e := filepath.EvalSymlinks(filepath.Dir(*dir))
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	dest := filepath.Join(parent, filepath.Base(*dir))
	rel, e := filepath.Rel(proj, dest)
	if e != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		fmt.Fprintln(errw, "comparison output must be outside project")
		return 3
	}
	if e = os.Mkdir(dest, 0700); e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	summary, e := comparison.Run(ctx, p, dest, func(ctx context.Context, c comparison.Case, caseDir string) (*runner.Result, bool, error) {
		if e := os.Mkdir(caseDir, 0700); e != nil {
			return nil, false, e
		}
		b, e := yaml.Marshal(c.Scenario)
		if e != nil {
			return nil, false, e
		}
		path := filepath.Join(caseDir, "scenario.yaml")
		if e = os.WriteFile(path, b, 0600); e != nil {
			return nil, false, e
		}
		callArgs := []string{"--project", *project, "--out", filepath.Join(caseDir, "evidence")}
		if *policy != "" {
			callArgs = append(callArgs, "--runtime-policy", *policy)
		}
		callArgs = append(callArgs, path)
		cleanup := false
		code := runCommand(ctx, callArgs, io.Discard, io.Discard, "", func(r ledger.Record) error {
			if r.Phase == "teardown" && r.Event == "end" && r.Status == "ok" {
				cleanup = true
			}
			return nil
		})
		raw, e := os.ReadFile(filepath.Join(caseDir, "evidence", "result.json"))
		if e != nil {
			return nil, cleanup, e
		}
		var r runner.Result
		if e = json.Unmarshal(raw, &r); e != nil {
			return nil, cleanup, e
		}
		if code == 3 {
			return &r, cleanup, errors.New("engine unscored")
		}
		return &r, cleanup, nil
	}, func(s comparison.Summary) error {
		return comparison.SaveFile(filepath.Join(dest, "comparison.json"), s)
	})
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.Encode(summary)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	for _, o := range summary.Outcomes {
		if o.State != "passed" && o.State != "failed" {
			return 3
		}
	}
	return 0
}
