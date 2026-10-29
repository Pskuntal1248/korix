package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
	"go.yaml.in/yaml/v3"
)

// inferCmd inspects a repository and prints the evidence-backed runnable
// setup proposal. It never executes source, build or package scripts; an
// unready proposal prints its blocking questions instead of a setup.
func inferCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("infer", flag.ContinueOnError)
	fs.SetOutput(errw)
	emit := fs.Bool("emit-profile", false, "emit the onboarding profile YAML translated from the confirmed proposal instead of the proposal JSON; never executes anything")
	emitCand := fs.Bool("emit-candidates", false, "emit repo-derived experiment candidates (routes, check/workload/fault/agent) as JSON; candidates are unverified and never feed admission directly")
	emitExp := fs.Bool("emit-experiment", false, "emit a full onboarding profile from confirmed candidates (requires --name --context --business-path --preserve-paths --incident-id --agent-runtime --agent-entrypoint); executes nothing")
	answersProfile := fs.String("answers-profile", "", "reviewed authored profile supplying experiment answers without comma/command copying; requires --emit-experiment and explicit --business-path for command oracles")
	bizPath := fs.String("business-path", "", "operator-confirmed business check route; must be a derived check candidate")
	preservePaths := fs.String("preserve-paths", "", "comma-separated operator-confirmed unrelated preservation check routes; each must be a different derived check candidate")
	preserveIDs := fs.String("preserve-check-ids", "", "optional comma-separated names for the preservation checks, pairing 1:1 with --preserve-paths")
	preserveBodies := fs.String("preserve-bodies", "", "optional comma-separated body-contains expectations, pairing 1:1 with --preserve-paths")
	bizCheckID := fs.String("business-check-id", "", "optional name of the hidden business check the incident expects to fail (default business)")
	bizCommand := fs.String("business-command", "", "operator-authored independent oracle command; when set the business check runs it instead of an HTTP GET")
	agentTask := fs.String("agent-task", "", "operator-authored agent symptom statement (default engine task)")
	agentMaxSteps := fs.Int("agent-max-steps", 0, "optional agent step budget (0 = engine default)")
	limitSetup := fs.String("limit-setup", "", "optional setup budget (default 2m)")
	limitAgent := fs.String("limit-agent", "", "optional agent budget (default 2m)")
	limitManifest := fs.String("limit-manifest", "", "optional manifestation budget (default 30s)")
	limitGrade := fs.String("limit-grade", "", "optional grade budget (default 1m)")
	limitTeardown := fs.String("limit-teardown", "", "optional teardown budget (default 1m)")
	incidentID := fs.String("incident-id", "", "operator-confirmed incident recipe id; must map from a derived fault candidate")
	incidentKey := fs.String("incident-key", "", "incident recipe key (config recipes only)")
	incidentValue := fs.String("incident-value", "", "incident recipe value (config recipes only)")
	agentRuntime := fs.String("agent-runtime", "", "agent runtime: python or command")
	agentEntry := fs.String("agent-entrypoint", "", "agent entrypoint (operator decision, never inferred)")
	agentBuild := fs.String("agent-build", "", "agent build context for runtime command (the supported agent template directory)")
	name := fs.String("name", "", "operator-chosen onboarding profile name (required with --emit-profile)")
	contextDir := fs.String("context", "", "build context path relative to the project root (required with --emit-profile)")
	port := fs.Int("port", 0, "operator-confirmed container port when the proposal leaves it unresolved")
	readiness := fs.String("readiness-path", "", "operator-confirmed readiness path when the proposal leaves it unresolved")
	editable := fs.String("editable", "", "comma-separated inferred source inputs the agent may modify; each must be an inferred input")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix infer [--emit-profile --name NAME --context DIR [--port N] [--readiness-path PATH] [--editable a,b]] [--emit-candidates] [--emit-experiment --business-path P --preserve-paths P [--incident-id ID --agent-runtime R --agent-entrypoint E]] <project directory>")
		return 2
	}
	if *answersProfile != "" && !*emitExp {
		fmt.Fprintln(errw, "--answers-profile requires --emit-experiment")
		return 2
	}
	if *emitExp {
		p, c, err := repoinfer.DeriveCandidates(context.Background(), fs.Arg(0))
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		var edit []string
		if *editable != "" {
			edit = strings.Split(*editable, ",")
		}
		var preserves, preserveIDsList, preserveBodyList []string
		if *preservePaths != "" {
			preserves = strings.Split(*preservePaths, ",")
		}
		if *preserveIDs != "" {
			preserveIDsList = strings.Split(*preserveIDs, ",")
		}
		if *preserveBodies != "" {
			preserveBodyList = strings.Split(*preserveBodies, ",")
		}
		answers := repoinfer.ExperimentAnswers{
			Context: *contextDir, Name: *name, Port: *port, ReadinessPath: *readiness,
			Editable: edit, BusinessPath: *bizPath, BusinessCheckID: *bizCheckID, BusinessCommand: *bizCommand,
			PreservePaths: preserves, PreserveCheckIDs: preserveIDsList, PreserveBodies: preserveBodyList,
			IncidentID: *incidentID, IncidentKey: *incidentKey, IncidentValue: *incidentValue,
			AgentRuntime: *agentRuntime, Entrypoint: *agentEntry, AgentBuild: *agentBuild,
			AgentTask: *agentTask, AgentMaxSteps: *agentMaxSteps,
			LimitSetup: *limitSetup, LimitAgent: *limitAgent, LimitManifest: *limitManifest,
			LimitGrade: *limitGrade, LimitTeardown: *limitTeardown,
		}
		if *answersProfile != "" {
			reviewed, loadErr := onboarding.Load(*answersProfile)
			if loadErr != nil {
				fmt.Fprintln(errw, loadErr)
				return 3
			}
			answers, err = repoinfer.AnswersFromProfile(reviewed)
			if err != nil {
				fmt.Fprintln(errw, err)
				return 3
			}
			if answers.BusinessCommand != "" {
				answers.BusinessPath = *bizPath
			}
		}
		prof, err := p.ExperimentProfile(c, answers)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		b, err := yaml.Marshal(prof)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		if _, err = out.Write(b); err != nil {
			return 3
		}
		fmt.Fprintln(errw, "experiment profile emitted from confirmed candidates; it still cannot run without the scored measured-profile admission gate and an LLM configuration, and nothing has executed")
		return 0
	}
	if *emitCand {
		_, c, err := repoinfer.DeriveCandidates(context.Background(), fs.Arg(0))
		if err != nil {
			fmt.Fprintln(errw, err)
			return 3
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(c); err != nil {
			return 3
		}
		if len(c.Routes) == 0 && len(c.Faults) == 0 {
			fmt.Fprintln(errw, "no experiment candidates derivable from this repository's bounded source evidence")
			return 3
		}
		return 0
	}
	p, err := repoinfer.Propose(context.Background(), fs.Arg(0))
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	if !*emit {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err = enc.Encode(p); err != nil {
			return 3
		}
		if !p.Ready {
			return 3
		}
		return 0
	}
	var edit []string
	if *editable != "" {
		edit = strings.Split(*editable, ",")
	}
	prof, err := p.OnboardingProfile(repoinfer.OnboardingAnswers{
		Context:       *contextDir,
		Name:          *name,
		Port:          *port,
		ReadinessPath: *readiness,
		Editable:      edit,
	})
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	b, err := yaml.Marshal(prof)
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	if _, err = out.Write(b); err != nil {
		return 3
	}
	// The emitted profile is the application-facing setup only. The
	// experiment sections stay operator-authored; onboarding.Compile rejects
	// the profile until they are present, so this output cannot run as-is.
	fmt.Fprintf(errw, "profile emits app setup only; operator must still author: %s\n", strings.Join(repoinfer.RemainingOperatorFields, ", "))
	return 0
}
