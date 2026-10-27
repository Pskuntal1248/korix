package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

// newBackend builds the backend for a run. Tests replace it with a fake;
// production uses the Docker backend, which needs a Docker daemon.
var newBackend = func(runID, projectDir string) runner.Backend {
	return dockerbackend.NewOS(runID, projectDir)
}

func newRunID() string { return fmt.Sprintf("run-%d", time.Now().UnixNano()) }

// runCmd runs supported resilience, custom fault or incident scenarios through
// the shared engine. Comparison expands fresh cases via compareCmd; unsupported
// runtime/fault/tool combinations are refused, never silently downgraded.
//
// Exit codes: 0 the configured checks passed at grading; 1 they did not (an
// app result); 3 the run could not be scored (environment failure or a Korix
// error); 2 usage.
func runCmd(args []string, out, errw io.Writer) int {
	return runCommand(context.Background(), args, out, errw, "", nil)
}
func runCommand(parent context.Context, args []string, out, errw io.Writer, fixedID string, observe func(ledger.Record) error) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(errw)
	policyFile := fs.String("runtime-policy", "", "operator JSON resource/trust policy; required for restricted multi-service adapter")
	project := fs.String("project", ".", "project directory (relative build contexts and files resolve here)")
	envFile := fs.String("env-file", "", "optional literal env file for the model key only; exported environment wins")
	outDir := fs.String("out", "", "directory for result.json and ledger.jsonl (default korix-results/<run id>)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix run [--project DIR] [--out DIR] <scenario.yaml>")
		return 2
	}
	s, ok := load(fs.Arg(0), errw)
	if !ok {
		return 1
	}
	// Resolve before any model key read or Docker side effect.
	if _, _, err := s.ResolveIncident(); err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 3
	}
	withAgent := (s.Mode == scenario.ModeCustomFault || s.Mode == scenario.ModeIncidentLibrary) && s.Agent != nil
	if s.Mode != scenario.ModeResilience && !withAgent {
		fmt.Fprintf(errw, "error: %s mode cannot run yet. Runnable: resilience (no agent) and custom_fault with an agent in a container.\n", s.Mode)
		return 3
	}
	if withAgent {
		if err := agentSupport(s); err != nil {
			fmt.Fprintf(errw, "error: %v\n", err)
			return 3
		}
	}
	if err := s.CheckPaths(*project); err != nil {
		fmt.Fprintf(errw, "%s: %v\n", fs.Arg(0), err)
		return 1
	}
	var runtimePolicy application.Policy
	var preparedGraph *application.ComposePlan
	if s.App.Compose != nil {
		if *policyFile == "" {
			fmt.Fprintln(errw, "Compose needs --runtime-policy: explicit operator resource/build trust policy")
			return 3
		}
		f, e := os.Open(*policyFile)
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		dec := json.NewDecoder(io.LimitReader(f, 65537))
		dec.DisallowUnknownFields()
		e = dec.Decode(&runtimePolicy)
		var extra any
		if e == nil && dec.Decode(&extra) != io.EOF {
			e = fmt.Errorf("one policy document required")
		}
		f.Close()
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		prepared, e := graphbackend.Prepare(*project, s.App.Compose.File, runtimePolicy)
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		preparedGraph = &prepared
		ids := map[string]bool{}
		for _, svc := range prepared.Application.Services {
			ids[svc.ID] = true
		}
		for _, c := range s.Checks {
			if c.Target != "" && !ids[c.Target] {
				fmt.Fprintln(errw, "hidden check target missing from graph")
				return 3
			}
		}
		resolved, _, e := s.ResolveIncident()
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		for _, f := range resolved.Faults {
			if !ids[f.Target] || f.Type != scenario.FaultConfigFailure || f.ConfigSource() != "env" {
				fmt.Fprintln(errw, "graph fault target/type unsupported")
				return 3
			}
		}

		// Include imported build contexts in private artifact exclusion BEFORE mkdir/key reads.
		for _, svc := range prepared.Application.Services {
			if svc.Build != nil {
				tmp := *s
				tmp.App = scenario.App{Build: &scenario.Build{Context: svc.Build.Context}}
				dest := *outDir
				if dest == "" {
					dest = "korix-results"
				}
				if e = checkOutputIsolation(&tmp, *project, dest); e != nil {
					fmt.Fprintln(errw, e)
					return 3
				}
			}
		}
	}
	runID := fixedID
	if runID == "" {
		runID = newRunID()
	}
	dir := *outDir
	if dir == "" {
		dir = filepath.Join("korix-results", runID)
	}
	if err := checkOutputIsolation(s, *project, dir); err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 3
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 3
	}
	l, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"), runID)
	if err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 3
	}
	defer l.Close()
	l.Observe(observe)

	ctx, stop := signal.NotifyContext(parent, os.Interrupt)
	defer stop()
	var be runner.Backend
	var ag runner.Agent
	if withAgent {
		ab := newAgentBackend(runID, *project)
		if s.App.Compose != nil {
			graph := graphbackend.NewOS(runID, *project, runtimePolicy)
			graph.ExpectedInputDigest = preparedGraph.InputDigest
			ab = graph
		}
		a, closer, err := newAgentWithEnv(s, ab, runID, dir, *envFile)
		if err != nil {
			fmt.Fprintf(errw, "error: %v\n", err)
			return 3
		}
		defer closer.Close()
		be, ag = ab, a
	} else {
		be = newBackend(runID, *project)
		if s.App.Compose != nil {
			graph := graphbackend.NewOS(runID, *project, runtimePolicy)
			graph.ExpectedInputDigest = preparedGraph.InputDigest
			be = graph
		}
	}
	if _, recipe, err := s.ResolveIncident(); err == nil && recipe != nil {
		manifest, _ := json.MarshalIndent(struct {
			Recipe  *scenario.IncidentRecipe `json:"recipe"`
			Binding *scenario.Incident       `json:"binding"`
		}{recipe, s.Incident}, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, "incident-manifest.json"), append(manifest, '\n'), 0600); err != nil {
			fmt.Fprintf(errw, "error: %v\n", err)
			return 3
		}
	}
	if preparedGraph != nil {
		data, e := json.MarshalIndent(preparedGraph, "", "  ")
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		if e = os.WriteFile(filepath.Join(dir, "application-plan.json"), append(data, '\n'), 0600); e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
	}
	res, runErr := runner.Run(ctx, s, be, ag, l)
	if res == nil {
		fmt.Fprintf(errw, "error: %v\n", runErr)
		return 3
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	resultPath := filepath.Join(dir, "result.json")
	if err := os.WriteFile(resultPath, append(b, '\n'), 0o644); err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 3
	}
	summarize(out, res, resultPath, runErr)
	switch {
	case !res.Scored:
		return 3
	case res.Passed:
		return 0
	}
	return 1
}

func summarize(w io.Writer, r *runner.Result, path string, runErr error) {
	switch {
	case !r.Scored:
		fmt.Fprintf(w, "NOT SCORED: %s/%s. This says nothing about the app.\n", r.Class, r.Reason)
	case r.Passed:
		fmt.Fprintln(w, "PASSED: the configured checks passed at grading (this does not show the app stayed healthy throughout)")
	default:
		fmt.Fprintf(w, "FAILED: %s/%s\n", r.Class, r.Reason)
	}
	if r.FaultManifested != nil {
		fmt.Fprintf(w, "fault manifested: %v\n", *r.FaultManifested)
	}
	for _, in := range r.Injections {
		fmt.Fprintf(w, "injection %s applied=%v: %s\n", in.FaultID, in.Applied, in.Evidence)
	}
	if r.CleanupError != "" {
		fmt.Fprintf(w, "cleanup error: %s\n", r.CleanupError)
	}
	if runErr != nil && !r.Scored {
		fmt.Fprintf(w, "error: %v\n", runErr)
	}
	fmt.Fprintf(w, "result: %s\n", path)
}
