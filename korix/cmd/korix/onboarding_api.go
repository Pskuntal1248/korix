package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/llmbroker"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"go.yaml.in/yaml/v3"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type serverProject struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Project       string         `json:"project"`
	Policy        string         `json:"runtime_policy,omitempty"`
	ModelApproval *modelApproval `json:"model_approval,omitempty"`
}
type ownedBinding struct {
	ProjectSnapshot *sourceprep.ProjectPlan `json:"project_snapshot,omitempty"`
	Source          *sourceprep.Plan        `json:"source,omitempty"`
	PlanSHA         string                  `json:"plan_sha256"`
	ProjectID       string                  `json:"project_id"`
	Profile         string                  `json:"profile_yaml"`
	ConfigSHA       string                  `json:"config_sha256"`
}

// openRouterModelsURL is the provider's public model catalog used by the
// pre-claim model/tool compat preflight. It is a package variable so tests
// can point the check at a local fake instead of the network.
var openRouterModelsURL = "https://openrouter.ai/api/v1/models"

func configureOnboarding(api *localapi.Server, projects []serverProject, history string) error {
	if len(projects) == 0 {
		return nil
	}
	root := filepath.Join(history, ".onboarding")
	if e := os.MkdirAll(root, 0700); e != nil {
		return e
	}
	st, e := os.Lstat(root)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("registration root must be real directory")
	}
	if e = os.Chmod(root, 0700); e != nil {
		return e
	}
	var mu sync.Mutex
	known := map[string]serverProject{}
	public := []localapi.Project{}
	for _, p := range projects {
		if p.ModelApproval != nil {
			api.OperatorModelApproval = true
		}
		known[p.ID] = p
		public = append(public, localapi.Project{ID: p.ID, Name: p.Name})
	}
	configDigest := func(p serverProject) (string, error) {
		b, e := json.Marshal(p)
		if e != nil {
			return "", e
		}
		if p.Policy != "" {
			v, e := os.ReadFile(p.Policy)
			if e != nil {
				return "", e
			}
			b = append(b, v...)
		}
		h := sha256.Sum256(b)
		return hex.EncodeToString(h[:]), nil
	}
	compile := func(binding ownedBinding) (localapi.Experiment, execution.Execute, error) {
		p, ok := known[binding.ProjectID]
		if !ok {
			return localapi.Experiment{}, nil, errors.New("unknown project")
		}
		want, e := configDigest(p)
		if e != nil || want != binding.ConfigSHA {
			return localapi.Experiment{}, nil, errors.New("project policy/config changed")
		}
		if binding.ProjectSnapshot != nil {
			if binding.Source != nil || !snapshotDigest(binding.ProjectSnapshot.Digest) {
				return localapi.Experiment{}, nil, errors.New("invalid project snapshot identity")
			}
			p.Project = filepath.Join(root, ".projects", binding.ProjectSnapshot.Digest)
			if e = sourceprep.VerifyProject(p.Project, *binding.ProjectSnapshot); e != nil {
				return localapi.Experiment{}, nil, e
			}
		}
		if binding.Source != nil {
			if len(binding.Source.Digest) != 64 || strings.Trim(binding.Source.Digest, "0123456789abcdef") != "" {
				return localapi.Experiment{}, nil, errors.New("invalid source identity")
			}
			p.Project = filepath.Join(root, ".sources", binding.Source.Digest)
			p.Policy = ""
			if e = sourceprep.VerifySnapshot(p.Project, *binding.Source); e != nil {
				return localapi.Experiment{}, nil, e
			}
		}
		profile, e := onboarding.Parse(strings.NewReader(binding.Profile))
		if e != nil {
			return localapi.Experiment{}, nil, e
		}
		if profile.Agent == nil || profile.Agent.LLM != nil {
			return localapi.Experiment{}, nil, errors.New("browser model configuration forbidden")
		}
		if p.ModelApproval != nil {
			if e = p.ModelApproval.match(binding.ProjectID, profile, time.Now()); e != nil {
				return localapi.Experiment{}, nil, e
			}
			p.ModelApproval.apply(&profile)
		}
		c, e := onboarding.Compile(profile, p.Project, p.Policy)
		if e != nil {
			return localapi.Experiment{}, nil, e
		}
		planBytes, e := json.Marshal(c.Admission)
		if e != nil {
			return localapi.Experiment{}, nil, e
		}
		digest := sha256.Sum256(planBytes)
		if binding.PlanSHA != hex.EncodeToString(digest[:]) {
			return localapi.Experiment{}, nil, errors.New("admitted project declaration changed; re-onboard")
		}
		raw, e := yaml.Marshal(c.Scenario)
		if e != nil {
			return localapi.Experiment{}, nil, e
		}
		b, _ := json.Marshal(binding)
		h := sha256.Sum256(b)
		id := "owned-" + hex.EncodeToString(h[:16])
		exp := localapi.Experiment{ID: id, Name: profile.Name, Mode: "incident_library", Available: true}
		fn := func(ctx context.Context, runID, dir string, emit execution.Emit) (json.RawMessage, error) {
			original := known[binding.ProjectID]
			now, e := configDigest(original)
			if e != nil || now != want {
				return nil, errors.New("operator policy changed; re-onboard")
			}
			if binding.ProjectSnapshot != nil {
				if e = sourceprep.VerifyProject(p.Project, *binding.ProjectSnapshot); e != nil {
					return nil, e
				}
			}
			if binding.Source != nil {
				if e = sourceprep.VerifySnapshot(p.Project, *binding.Source); e != nil {
					return nil, e
				}
			}
			recheck, e := onboarding.Compile(profile, p.Project, p.Policy)
			if e != nil {
				return nil, e
			}
			newPlan, e := json.Marshal(recheck.Admission)
			if e != nil || !bytes.Equal(newPlan, planBytes) {
				return nil, errors.New("admitted project inputs changed; re-onboard")
			}
			updated, e := yaml.Marshal(recheck.Scenario)
			if e != nil || !bytes.Equal(updated, raw) {
				return nil, errors.New("project declaration changed; re-onboard")
			}
			scratch, e := os.MkdirTemp(root, ".run-")
			if e != nil {
				return nil, e
			}
			defer os.RemoveAll(scratch)
			path := filepath.Join(scratch, "scenario.yaml")
			if e = durableEvidence(path, raw); e != nil {
				return nil, e
			}
			args := []string{"--project", p.Project, "--out", dir}
			var resolvedKey string
			var expLedger *experiment.Ledger
			if grant := original.ModelApproval; grant != nil {
				originalProfile, e := onboarding.Parse(strings.NewReader(binding.Profile))
				if e != nil {
					return nil, e
				}
				if e = grant.match(binding.ProjectID, originalProfile, time.Now()); e != nil {
					return nil, e
				}
				// Non-billing validation runs BEFORE the attempt is claimed:
				// a model without native tool calling or a misconfigured key
				// must fail without burning the attempt. Any billable probe
				// would belong after the claim, inside the claimed budget.
				if e = llmbroker.VerifyModelToolSupport(ctx, grant.Model, &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, openRouterModelsURL); e != nil {
					return nil, e
				}
				if resolvedKey, e = llmbroker.PrepareOpenRouterKeyWithPolicy(ctx, grant.EnvFile, "OPENROUTER_API_KEY", llmbroker.KeyLimitPolicy{MaxRunUSD: grant.MaxRunUSD, MaxKeyRemainingUSD: grant.MaxKeyRemainingUSD}); e != nil {
					return nil, e
				}
				// One experiment-owned, durable aggregate budget keyed by the
				// stable approval identity. Broker reconstruction, retries and
				// process restarts attach to the SAME allowance - never a reset.
				sc, e := scenario.Load(path)
				if e != nil {
					return nil, e
				}
				if sc.Agent == nil {
					return nil, errors.New("experiment run needs an agent configuration")
				}
				steps := sc.Agent.MaxSteps
				if steps <= 0 {
					steps = gateway.DefaultMaxCalls
				}
				if grant.MaxTokens > (1<<62)/grant.MaxCalls {
					return nil, errors.New("experiment budget token bound overflows")
				}
				// Accounting root is independent of the caller-selected history
				// directory: moving history cannot renew an approval's allowance.
				stateRoot, e := os.UserConfigDir()
				if e != nil {
					return nil, errors.New("stable budget storage unavailable")
				}
				totalTokens := grant.MaxTotalTokens
				if totalTokens == 0 {
					totalTokens = grant.MaxCalls * grant.MaxTokens
				}
				expLedger, e = experiment.OpenPersistedLedger(grant.ID, experiment.Budget{
					MaxUSD: grant.MaxRunUSD, MaxCalls: grant.MaxCalls, MaxTokens: totalTokens,
					MaxSteps: steps, MaxSeconds: int(sc.Limits.Agent.Duration / time.Second),
				}, time.Now(), filepath.Join(stateRoot, "korix", "model-budgets", grant.ID+".ledger.json"))
				if e != nil {
					return nil, e
				}
				defer expLedger.Close()
				// The attempt is claimed only after the durable budget exists:
				// a crash between them can never leave a claimed attempt with
				// invisible (zero-recorded) spend.
				if e = claimModelAttempt(history, *grant, runID, time.Now()); e != nil {
					return nil, e
				}
			}
			if p.Policy != "" {
				args = append(args, "--runtime-policy", p.Policy)
			}
			args = append(args, path)
			code := runCommandWithResolvedKey(ctx, args, io.Discard, io.Discard, runID, func(r ledger.Record) error {
				return emit("phase."+map[string]string{"start": "started", "end": "ended", "sample": "sample"}[r.Event], r)
			}, resolvedKey, expLedger)
			result, e := execution.ResultFile(dir)
			if e != nil {
				return nil, e
			}
			if code == 3 {
				return result, errors.New("engine unscored")
			}
			return result, nil
		}
		return exp, fn, nil
	}
	service := &localapi.Onboarding{Projects: public}
	service.Discover = func(ctx context.Context, id string) (any, error) {
		p, ok := known[id]
		if !ok {
			return nil, errors.New("project unavailable")
		}
		d, e := application.Discover(ctx, p.Project, application.DefaultScanPolicy())
		if e != nil || !d.Complete {
			return nil, errors.New("discovery incomplete")
		}

		candidates := []map[string]any{}
		for _, ev := range d.Evidence {
			if ev.Kind == "docker.build" {
				candidates = append(candidates, map[string]any{"kind": "single-build", "dockerfile": ev.Path, "context_candidate": filepath.ToSlash(filepath.Dir(ev.Path)), "confirmed": false, "required": []string{"confirm build context and Dockerfile", "container HTTP port", "HTTP readiness path/status", "owner business checks and preservation", "incident binding and container agent"}})
			}
			if ev.Kind == "compose.manifest" {
				candidate := map[string]any{"kind": "compose", "file": ev.Path, "admitted": false, "required": []string{"operator resource policy", "select primary HTTP service", "incident binding", "agent and owner business/preservation checks"}}
				if p.Policy != "" {
					policy, e := admission.LoadPolicy(p.Policy)
					if e == nil {
						plan, e := graphbackend.Prepare(p.Project, ev.Path, policy)
						if e == nil {
							candidate["admitted"] = true
							services := []map[string]any{}
							for _, v := range plan.Application.Services {
								services = append(services, map[string]any{"id": v.ID, "port": v.Port, "readiness_type": v.ReadinessType, "readiness_path": v.ReadinessPath, "depends_on": v.DependsOn})
							}
							candidate["services"] = services
						} else {
							candidate["reason"] = "outside supported Compose/runtime subset; no execution or fallback"
						}
					}
				}
				candidates = append(candidates, candidate)
			}
		}
		return map[string]any{"project_id": id, "candidates": candidates, "incident_catalog": scenario.IncidentCatalog(), "discovery": d, "required_owner_inputs": []string{"select existing image/Dockerfile or admitted compose and primary", "explicit port and HTTP readiness for single app", "pinned incident and expected business symptom", "native/scripted container agent with explicit tool grants; API models disabled", "business checks and unrelated preservation", "optional data/config/restart and phase limits"}, "automatic_import": false, "executed": false}, nil
	}
	service.PrepareProject = func(ctx context.Context, id string, spec sourceprep.ProjectSpec) (sourceprep.ProjectPlan, error) {
		p, ok := known[id]
		if !ok {
			return sourceprep.ProjectPlan{}, errors.New("project unavailable")
		}
		return sourceprep.PrepareProject(ctx, p.Project, spec)
	}
	service.PrepareSource = func(ctx context.Context, id string, spec sourceprep.Spec) (sourceprep.Plan, error) {
		p, ok := known[id]
		if !ok {
			return sourceprep.Plan{}, errors.New("project unavailable")
		}
		return sourceprep.Prepare(ctx, p.Project, spec)
	}
	service.Register = func(ctx context.Context, in localapi.OnboardRequest) (localapi.Registration, execution.Execute, error) {
		mu.Lock()
		defer mu.Unlock()
		if ctx.Err() != nil {
			return localapi.Registration{}, nil, ctx.Err()
		}
		p, ok := known[in.ProjectID]
		if !ok {
			return localapi.Registration{}, nil, errors.New("project unavailable")
		}
		digest, e := configDigest(p)
		if e != nil {
			return localapi.Registration{}, nil, e
		}
		var profile onboarding.Profile
		if len(in.Profile) > 0 {
			profile, e = onboarding.ParseJSON(in.Profile)
		} else {
			profile, e = onboarding.Parse(strings.NewReader(in.ProfileYAML))
		}
		if e != nil {
			return localapi.Registration{}, nil, e
		}
		var projectSnapshot *sourceprep.ProjectPlan
		if in.ProjectSnapshot != nil {
			if in.Source != nil || in.ConfirmSource != "" || profile.Compose == "" || profile.Single != nil || p.Policy == "" {
				return localapi.Registration{}, nil, errors.New("project snapshots require an explicitly policy-admitted graph")
			}
			plan, e := sourceprep.PrepareProject(ctx, p.Project, *in.ProjectSnapshot)
			if e != nil || in.ConfirmProject != plan.Digest {
				return localapi.Registration{}, nil, errors.New("project plan must be explicitly confirmed")
			}
			projects := filepath.Join(root, ".projects")
			if e = os.MkdirAll(projects, 0700); e != nil {
				return localapi.Registration{}, nil, e
			}
			st, e := os.Lstat(projects)
			if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return localapi.Registration{}, nil, errors.New("unsafe project storage")
			}
			destination := filepath.Join(projects, plan.Digest)
			if _, e = os.Lstat(destination); os.IsNotExist(e) {
				if e = sourceprep.MaterializeProject(ctx, p.Project, destination, plan); e != nil {
					return localapi.Registration{}, nil, e
				}
			}
			if e = sourceprep.VerifyProject(destination, plan); e != nil {
				return localapi.Registration{}, nil, e
			}
			p.Project = destination
			projectSnapshot = &plan
		} else if in.ConfirmProject != "" {
			return localapi.Registration{}, nil, errors.New("project selection missing")
		}
		var source *sourceprep.Plan
		if in.Source != nil {
			plan, e := sourceprep.Prepare(ctx, p.Project, *in.Source)
			if e != nil || in.ConfirmSource != plan.Digest {
				return localapi.Registration{}, nil, errors.New("source plan must be explicitly confirmed")
			}
			if profile.Single == nil || profile.Single.Build == nil || profile.Single.Build.Context != "app" || (profile.Single.Build.Dockerfile != "" && profile.Single.Build.Dockerfile != "Dockerfile") || profile.Single.Build.Port != plan.Spec.Port || profile.Agent == nil || profile.Agent.Build == nil || profile.Agent.Build.Context != "agent" || (profile.Agent.Build.Dockerfile != "" && profile.Agent.Build.Dockerfile != "Dockerfile") || profile.Compose != "" || profile.Config != nil || profile.Data != nil {
				return localapi.Registration{}, nil, errors.New("source route requires generated app/agent contexts without graph state")
			}
			sources := filepath.Join(root, ".sources")
			if e = os.MkdirAll(sources, 0700); e != nil {
				return localapi.Registration{}, nil, e
			}
			st, e := os.Lstat(sources)
			if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return localapi.Registration{}, nil, errors.New("unsafe source storage")
			}
			destination := filepath.Join(sources, plan.Digest)
			if _, e = os.Lstat(destination); os.IsNotExist(e) {
				if e = sourceprep.Materialize(ctx, p.Project, destination, plan); e != nil {
					return localapi.Registration{}, nil, e
				}
			}
			if e = sourceprep.VerifySnapshot(destination, plan); e != nil {
				return localapi.Registration{}, nil, e
			}
			p.Project = destination
			p.Policy = ""
			source = &plan
		} else if in.ConfirmSource != "" {
			return localapi.Registration{}, nil, errors.New("source spec missing")
		}
		canonical, e := yaml.Marshal(profile)
		if e != nil {
			return localapi.Registration{}, nil, e
		}
		if profile.Agent == nil || profile.Agent.LLM != nil {
			return localapi.Registration{}, nil, errors.New("browser model configuration forbidden")
		}
		if grant := known[in.ProjectID].ModelApproval; grant != nil {
			if e = grant.match(in.ProjectID, profile, time.Now()); e != nil {
				return localapi.Registration{}, nil, e
			}
			grant.apply(&profile)
		}
		admitted, e := onboarding.Compile(profile, p.Project, p.Policy)
		if e != nil {
			return localapi.Registration{}, nil, e
		}
		plan, e := json.Marshal(admitted.Admission)
		if e != nil {
			return localapi.Registration{}, nil, e
		}
		sum := sha256.Sum256(plan)
		binding := ownedBinding{ProjectSnapshot: projectSnapshot, Source: source, ProjectID: in.ProjectID, Profile: string(canonical), ConfigSHA: digest, PlanSHA: hex.EncodeToString(sum[:])}
		exp, fn, e := compile(binding)
		if e != nil {
			return localapi.Registration{}, nil, e
		}
		path := filepath.Join(root, exp.ID+".json")
		_, e = os.Lstat(path)
		reused := e == nil
		if e != nil && !os.IsNotExist(e) {
			return localapi.Registration{}, nil, e
		}
		if reused {
			st, e := os.Lstat(path)
			b, e2 := os.ReadFile(path)
			expected, _ := json.Marshal(binding)
			if e != nil || e2 != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 || !bytes.Equal(b, expected) {
				return localapi.Registration{}, nil, errors.New("stored binding unavailable or changed")
			}
		}
		if !reused {
			entries, e := os.ReadDir(root)
			if e != nil || len(entries) >= 128 {
				return localapi.Registration{}, nil, errors.New("registration storage limit reached")
			}
			b, e := json.Marshal(binding)
			if e != nil {
				return localapi.Registration{}, nil, e
			}
			if len(b) > 2<<20 {
				return localapi.Registration{}, nil, errors.New("registration exceeds storage limit")
			}
			if e = durableEvidence(path, b); e != nil {
				return localapi.Registration{}, nil, e
			}
		}
		return localapi.Registration{Experiment: exp, Executed: false, Reused: reused, Missing: []string{"registration is not deployment, fault compatibility or model competence", "source/build/image reproducibility incomplete", "general code-only import unsupported"}}, fn, nil
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "owned-") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return errors.New("unsafe owned binding")
		}
		b, e := os.ReadFile(filepath.Join(root, entry.Name()))
		if e != nil || len(b) > 2<<20 {
			return errors.New("binding unreadable")
		}
		var binding ownedBinding
		if json.Unmarshal(b, &binding) != nil {
			return errors.New("binding invalid")
		}
		exp, fn, e := compile(binding)
		if e != nil {
			api.Experiments = append(api.Experiments, localapi.Experiment{ID: strings.TrimSuffix(entry.Name(), ".json"), Available: false, Reason: "operator project/config/profile changed; re-onboard"})
			continue
		}
		if entry.Name() != exp.ID+".json" {
			return errors.New("binding identity mismatch")
		}
		api.Experiments = append(api.Experiments, exp)
		api.Execute[exp.ID] = fn
	}
	api.Onboarding = service
	return nil
}

func snapshotDigest(s string) bool { return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == "" }
