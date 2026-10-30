// Command korix validates and plans agent-testing scenarios.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/plan"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

const version = "0.0.1-dev"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func usage(w io.Writer) {
	fmt.Fprint(w, `korix - test whether an AI agent can fix your broken app

Usage:
  korix validate [--project DIR] <scenario.yaml>
                                        check a scenario file; with --project, also
                                        check that referenced files exist inside DIR
  korix plan [--json] <scenario.yaml>   show the steps a run would take
  korix admit --project DIR [--runtime-policy FILE] scenario.yaml
                                        shared effect-free runtime admission
  korix onboard --project DIR [--runtime-policy FILE] [--scenario|--profile-digest] profile.yaml
                                        compile explicit own-app inputs, no execution
  korix prepare <project DIR>         static metadata discovery only (not runnable import)
  korix compare --plan|--out DIR comparison.json
                                        bounded fresh-run comparison (no paid models)
  korix agent-catalog scenario.yaml    export scoped MCP schemas only; no execution
  korix incidents                     list authored recipes and compatibility
  korix api-contract                  actual local route contract and examples
  korix serve --config FILE --history DIR --token-file FILE
                                        owner-local API, no public hosting
  korix compare-recorded-experiments DIR DIR  side-by-side recorded evidence only
  korix inspect-experiment --out DIR    reopen recorded retry summary, no execution
  korix inspect-run --out DIR [--private-trajectory]
                                        reopen local evidence without Docker/model calls
  korix recover-run --out DIR [--delete-data] [--confirm PLAN_SHA256]
                                        inspect/apply explicit abandoned runtime cleanup
  korix version

  korix data-load --plan plan.json --rows rows.json --db app.db --confirm-surrogate-keys
                                        apply a reviewed datagen plan+rows to a fresh local sqlite db
  korix run [--project DIR] [--out DIR] <scenario.yaml>
                                        run a scenario against Docker. resilience, custom_fault or incident_library
                                        with an explicitly configured container agent
`)
}

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		usage(errw)
		return 2
	}
	switch args[0] {
	case "compare-recorded-experiments":
		return compareRecordedCmd(args[1:], out, errw)
	case "inspect-experiment":
		return inspectExperimentCmd(args[1:], out, errw)
	case "agent-catalog":
		return agentCatalogCmd(args[1:], out, errw)
	case "recover-run":
		return reapCmd(args[1:], out, errw)
	case "onboard":
		return onboardCmd(args[1:], out, errw)
	case "inspect-run":
		return inspectCmd(args[1:], out, errw)
	case "admit":
		return admitCmd(args[1:], out, errw)
	case "compare":
		return compareCmd(args[1:], out, errw)
	case "serve":
		return serveCmd(args[1:], out, errw)
	case "api-contract":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if e := enc.Encode(localapi.Contract()); e != nil {
			return 3
		}
		return 0
	case "data-plan":
		return dataPlanCmd(os.Args[2:], os.Stdout, os.Stderr)
	case "data-load":
		return dataLoadCmd(args[1:], out, errw)
	case "data-generate":
		return dataGenerateCmd(args[1:], out, errw)
	case "capacity-probe":
		return capacityProbeCmd(args[1:], out, errw)
	case "bootstrap":
		return bootstrapCmd(args[1:], out, errw)
	case "profile-promote":
		return profilePromoteCmd(args[1:], out, errw)
	case "assess":
		return assessCmd(args[1:], out, errw)
	case "infer":
		return inferCmd(args[1:], out, errw)
	case "prepare":
		return prepareCmd(args[1:], out, errw)
	case "incidents":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(scenario.IncidentCatalog())
		return 0
	case "version":
		fmt.Fprintln(out, "korix", version)
		return 0
	case "help", "-h", "--help":
		usage(out)
		return 0
	case "validate":
		return validate(args[1:], out, errw)
	case "plan":
		return planCmd(args[1:], out, errw)
	case "run":
		return runCmd(args[1:], out, errw)
	}
	fmt.Fprintf(errw, "unknown command %q\n\n", args[0])
	usage(errw)
	return 2
}

func load(path string, errw io.Writer) (*scenario.Scenario, bool) {
	s, err := scenario.Load(path)
	if err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return nil, false
	}
	if err := s.Validate(); err != nil {
		fmt.Fprintf(errw, "%s: %v\n", path, err)
		return nil, false
	}
	return s, true
}

func validate(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(errw)
	project := fs.String("project", "", "project directory; check referenced files exist inside it")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix validate [--project DIR] <scenario.yaml>")
		return 2
	}
	s, ok := load(fs.Arg(0), errw)
	if !ok {
		return 1
	}
	if *project != "" {
		if err := s.CheckPaths(*project); err != nil {
			fmt.Fprintf(errw, "%s: %v\n", fs.Arg(0), err)
			return 1
		}
	}
	fmt.Fprintf(out, "ok: %s (%s mode, %d fault(s), %d check(s))\n", s.Metadata.Name, s.Mode, len(s.Faults), len(s.Checks))
	if *project == "" {
		fmt.Fprintln(out, "note: referenced files were not checked (use --project DIR)")
	}
	return 0
}

func planCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(errw)
	asJSON := fs.Bool("json", false, "print the plan as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix plan [--json] <scenario.yaml>")
		return 2
	}
	s, ok := load(fs.Arg(0), errw)
	if !ok {
		return 1
	}
	p, err := plan.Build(s)
	if err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 1
	}
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(p)
		return 0
	}
	fmt.Fprintf(out, "Scenario %s (%s mode)\n", p.Scenario, p.Mode)
	for i, st := range p.Steps {
		limit := ""
		if st.Limit > 0 {
			limit = fmt.Sprintf("  [limit %s]", st.Limit)
		}
		fmt.Fprintf(out, "%2d. %-9s %s%s\n", i+1, st.Phase, st.Action, limit)
	}
	fmt.Fprintf(out, "Agent runs: %d\n", p.Runs)
	return 0
}
