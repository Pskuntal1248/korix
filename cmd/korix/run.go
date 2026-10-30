package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/pglock"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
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
	return runCommandWithResolvedKey(parent, args, out, errw, fixedID, observe, "")
}
func runCommandWithResolvedKey(parent context.Context, args []string, out, errw io.Writer, fixedID string, observe func(ledger.Record) error, resolvedKey string, shared ...*experiment.Ledger) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(errw)
	experimentID := fs.String("experiment", "", "stable repair experiment identity; requires --experiment-budget and --attempts")
	experimentBudget := fs.String("experiment-budget", "", "explicit aggregate budget JSON (USD/calls/input+output tokens/steps/seconds)")
	attempts := fs.Int("attempts", 1, "maximum fresh repair attempts under one experiment budget")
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

	if *experimentID != "" || *experimentBudget != "" || *attempts != 1 {
		if len(shared) > 0 || resolvedKey != "" {
			fmt.Fprintln(errw, "nested repair experiment not permitted")
			return 2
		}
		return runRepairExperiment(parent, s, *project, *policyFile, *envFile, *outDir, *experimentID, *experimentBudget, *attempts, out, errw)
	}
	return runPreparedScenario(parent, s, *project, *policyFile, *envFile, *outDir, out, errw, fixedID, observe, resolvedKey, shared...)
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

func appendAckEvidence(path string, event ackwork.Event) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if e != nil {
		return e
	}
	b, e := json.Marshal(event)
	if e == nil {
		_, e = f.Write(append(b, '\n'))
	}
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	directory, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	return errors.Join(directory.Sync(), directory.Close())
}

func appendRecoveryEvidence(path string, event sqliterecovery.Event) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if e = json.NewEncoder(f).Encode(event); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	return ce
}

func appendSourceEvidence(path string, ev sourcerepair.Event) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if e = json.NewEncoder(f).Encode(ev); e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	return errors.Join(d.Sync(), d.Close())
}

func appendLockEvidence(path string, ev pglock.Event) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if e = json.NewEncoder(f).Encode(ev); e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	return errors.Join(d.Sync(), d.Close())
}

// runPreparedScenario is the execution core shared by korix run (which loads
// and validates scenario YAML first) and korix bootstrap (which constructs
// its bounded baseline scenario in-process; see bootstrap.go). Everything
// from admission through the runner, evidence files, and exit-code mapping
// is identical for both entry points.
func runPreparedScenario(parent context.Context, s *scenario.Scenario, project, policyFile, envFile, outDir string, out, errw io.Writer, fixedID string, observe func(ledger.Record) error, resolvedKey string, shared ...*experiment.Ledger) int {
	return runPreparedScenarioReset(parent, s, project, policyFile, envFile, outDir, out, errw, fixedID, observe, resolvedKey, nil, shared...)
}
func runPreparedScenarioReset(parent context.Context, s *scenario.Scenario, project, policyFile, envFile, outDir string, out, errw io.Writer, fixedID string, observe func(ledger.Record) error, resolvedKey string, reset *statelessExperiment, shared ...*experiment.Ledger) int {
	admitted, e := admission.Compile(s, project, policyFile)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	withAgent := !s.Mode.WithoutAgent()
	runtimePolicy := admitted.Policy
	preparedGraph := admitted.Graph
	if preparedGraph != nil {
		prepared := *preparedGraph
		// Include imported build contexts in private artifact exclusion BEFORE mkdir/key reads.
		for _, svc := range prepared.Application.Services {
			if svc.Build != nil {
				tmp := *s
				tmp.App = scenario.App{Build: &scenario.Build{Context: svc.Build.Context}}
				dest := outDir
				if dest == "" {
					dest = "korix-results"
				}
				if e = checkOutputIsolation(&tmp, project, dest); e != nil {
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
	dir := outDir
	if dir == "" {
		dir = filepath.Join("korix-results", runID)
	}
	if err := checkOutputIsolation(s, project, dir); err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 3
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintf(errw, "error: %v\n", err)
		return 3
	}

	unlock, err := lockRun(dir)
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	defer unlock()
	if err = recordOwner(dir, runID); err != nil {
		fmt.Fprintln(errw, err)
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
		ab := newAgentBackend(runID, project)
		if reset != nil {
			concrete, ok := ab.(*dockerbackend.Backend)
			if !ok {
				fmt.Fprintln(errw, "finite reset requires Docker backend")
				return 3
			}
			concrete.ExpectedAppImage = reset.appImage
			concrete.InternalNetwork = true
			concrete.PreparedAgentImage = reset.agentImage
		}
		if s.App.Compose != nil {
			graph := newGraphAgentBackend(runID, project, runtimePolicy)
			if admitted.Acknowledged != nil {
				graph.ExpectedAckSHA256 = admitted.Acknowledged.SHA256
			}
			if admitted.Fresh != nil {
				graph.ExpectedFreshSHA256 = admitted.Fresh.SHA256
			}
			graph.FreshWriteSink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "fresh-write-receipts.jsonl"), event)
			}
			graph.FreshSink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "fresh-work.jsonl"), event)
			}
			graph.AckSink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "acknowledged-work.jsonl"), event)
			}
			graph.ReplaySink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "acknowledged-replay.jsonl"), event)
			}
			graph.LockSink = func(event pglock.Event) error {
				return appendLockEvidence(filepath.Join(dir, "postgres-lock.jsonl"), event)
			}
			graph.RecoverySink = func(event sqliterecovery.Event) error {
				return appendRecoveryEvidence(filepath.Join(dir, "sqlite-recovery.jsonl"), event)
			}
			if admitted.Postgres != nil {
				graph.ExpectedPostgresSHA256 = admitted.Postgres.FixtureSHA256
			}
			graph.ExpectedInputDigest = preparedGraph.InputDigest
			if admitted.Data != nil {
				graph.ExpectedDataSHA256 = admitted.Data.FixtureSHA256
			}
			ab = graph
		}
		if admitted.Source != nil {
			if pin, ok := ab.(interface{ PinSourceFault(string) }); ok {
				pin.PinSourceFault(admitted.SourceFaultSHA256)
			} else {
				fmt.Fprintln(errw, "source fault identity pin unavailable")
				return 3
			}
		}
		var scoredEnf *admission.ScoredEnforcement
		if s.App.Compose == nil {
			scoredEnf = admitted.Scored
		}
		var sharedLedger *experiment.Ledger
		if len(shared) > 0 {
			sharedLedger = shared[0]
		}
		a, closer, err := newAgentWithSharedLedger(s, ab, runID, dir, envFile, resolvedKey, sharedLedger, scoredEnf)
		if err != nil {
			fmt.Fprintf(errw, "error: %v\n", err)
			return 3
		}
		defer closer.Close()
		be, ag = ab, a
	} else {
		be = newBackend(runID, project)
		if e := applyMeasurementMemory(parent, be); e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		if s.App.Compose == nil {
			if e := applyScoredCaps(be, nil, admitted.Scored); e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
		}
		if s.App.Compose != nil {
			graph := graphbackend.NewOS(runID, project, runtimePolicy)
			if admitted.Acknowledged != nil {
				graph.ExpectedAckSHA256 = admitted.Acknowledged.SHA256
			}
			if admitted.Fresh != nil {
				graph.ExpectedFreshSHA256 = admitted.Fresh.SHA256
			}
			graph.FreshWriteSink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "fresh-write-receipts.jsonl"), event)
			}
			graph.FreshSink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "fresh-work.jsonl"), event)
			}
			graph.AckSink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "acknowledged-work.jsonl"), event)
			}
			graph.ReplaySink = func(event ackwork.Event) error {
				return appendAckEvidence(filepath.Join(dir, "acknowledged-replay.jsonl"), event)
			}
			graph.LockSink = func(event pglock.Event) error {
				return appendLockEvidence(filepath.Join(dir, "postgres-lock.jsonl"), event)
			}
			graph.RecoverySink = func(event sqliterecovery.Event) error {
				return appendRecoveryEvidence(filepath.Join(dir, "sqlite-recovery.jsonl"), event)
			}
			if admitted.Postgres != nil {
				graph.ExpectedPostgresSHA256 = admitted.Postgres.FixtureSHA256
			}
			graph.ExpectedInputDigest = preparedGraph.InputDigest
			if admitted.Data != nil {
				graph.ExpectedDataSHA256 = admitted.Data.FixtureSHA256
			}
			be = graph
		}
	}
	if admitted.Source != nil {
		// Baselines bind declared inputs through the prepared pristine
		// snapshot plan exactly like scored repairs; the wiring is not
		// agent-only (an agentless backend still builds from the snapshot).
		// The snapshot dir must be absolute: the backend resolves relative
		// build contexts against the project dir, which is NOT necessarily
		// the process cwd (bootstrap --project), while the run dir is.
		configure, ok := be.(interface {
			ConfigureSource(sourcerepair.Plan, string, func(sourcerepair.Event) error) error
		})
		if !ok {
			fmt.Fprintln(errw, "source repair backend unavailable")
			return 3
		}
		candDir, e := filepath.Abs(filepath.Join(dir, "source-candidate"))
		if e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
		if e := configure.ConfigureSource(*admitted.Source, candDir, func(ev sourcerepair.Event) error {
			return appendSourceEvidence(filepath.Join(dir, "source-repair.jsonl"), ev)
		}); e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
	}
	if _, recipe, err := s.ResolveIncident(); err == nil && recipe != nil {
		manifest, _ := json.MarshalIndent(struct {
			Recipe  *scenario.IncidentRecipe `json:"recipe"`
			Binding *scenario.Incident       `json:"binding"`
		}{recipe, s.Incident}, "", "  ")
		if err := durableEvidence(filepath.Join(dir, "incident-manifest.json"), append(manifest, '\n')); err != nil {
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
		if e = durableEvidence(filepath.Join(dir, "application-plan.json"), append(data, '\n')); e != nil {
			fmt.Fprintln(errw, e)
			return 3
		}
	}
	if admitted.Source != nil || admitted.Recovery != nil || admitted.Config != nil || admitted.Acknowledged != nil {
		raw, e := json.MarshalIndent(struct {
			APIVersion   string `json:"api_version"`
			Config       any    `json:"config,omitempty"`
			Fresh        any    `json:"fresh,omitempty"`
			Acknowledged any    `json:"acknowledged,omitempty"`
			Recovery     any    `json:"recovery,omitempty"`
			Source       any    `json:"source,omitempty"`
		}{"korix/run-contract-v1alpha1", admitted.Config, admitted.Fresh, admitted.Acknowledged, admitted.Recovery, admitted.Source}, "", "  ")
		if e == nil {
			e = durableEvidence(filepath.Join(dir, "run-contract.json"), append(raw, '\n'))
		}
		if e != nil {
			fmt.Fprintln(errw, "cannot persist explicit run contract")
			return 3
		}
	}
	if reset != nil {
		old := observe
		l.Observe(func(row ledger.Record) error {
			if old != nil {
				if e := old(row); e != nil {
					return e
				}
			}
			if row.Event == "start" && row.Phase == "baseline" {
				return reset.verify(ctx, be, dir)
			}
			return nil
		})
	}
	res, runErr := runner.Run(ctx, s, be, ag, l)
	if source, ok := be.(interface {
		RuntimeImages() []dockercli.ImageIdentity
	}); ok {
		evidence := map[string]any{"api_version": "korix/runtime-images-v1alpha1", "images": source.RuntimeImages(), "caveat": "Observed local image identities; no source/build/registry reproducibility proof. Seed helper identity is observed when it executes; missing entries do not establish completion."}
		data, e := json.MarshalIndent(evidence, "", "  ")
		if e == nil {
			e = durableEvidence(filepath.Join(dir, "runtime-images.json"), append(data, '\n'))
		}
		if e != nil {
			if res != nil {
				res.Scored = false
				res.Passed = false
				res.Reason = "image_evidence_write_failed"
			}
			runErr = errors.Join(runErr, e)
		}
	}

	if graph, ok := be.(*graphbackend.Backend); ok && graph.DataEvidence != nil {
		data, e := json.MarshalIndent(graph.DataEvidence, "", "  ")
		if e == nil {
			e = durableEvidence(filepath.Join(dir, "data-seed.json"), append(data, '\n'))
		}
		if e != nil {
			if res != nil {
				res.Scored = false
				res.Passed = false
				res.Reason = "data_evidence_write_failed"
			}
			runErr = errors.Join(runErr, e)
		}
	}
	if res == nil {
		fmt.Fprintf(errw, "error: %v\n", runErr)
		return 3
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	resultPath := filepath.Join(dir, "result.json")
	if err := durableEvidence(resultPath, append(b, '\n')); err != nil {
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
