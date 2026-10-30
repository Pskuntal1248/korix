package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourceprep"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A deliberately finite contract, not arbitrary-app or volume equivalence.
func statelessExperimentSupported(s *scenario.Scenario) error {
	if s != nil && s.Mode == scenario.ModeIncidentLibrary {
		resolved, _, err := s.ResolveIncident()
		if err != nil {
			return err
		}
		s = resolved
	}

	if s == nil || s.Mode != scenario.ModeCustomFault || s.Agent == nil || s.Agent.Runtime != "command" || s.Agent.Build == nil || s.App.Compose != nil || s.App.Source != nil || s.App.Data != nil || s.App.Config != nil || len(s.App.WritablePaths) != 0 || s.Benchmark != nil {
		return errors.New("supported subset: custom_fault stateless single image/build app, command agent build, no data/config/source/graph")
	}
	// Read-only, controller-owned HTTP sampling introduces no reset state.
	// The whole scenario/workload remains in the bound digest and each attempt
	// starts fresh counters/sinks. Never admit a stateful workload via this gate.
	if s.Workload != nil {
		if err := s.Validate(); err != nil {
			return errors.New("finite read-only workload bounds invalid")
		}
		selected := map[string]bool{}
		for _, id := range s.Workload.Checks {
			selected[id] = true
		}
		for _, check := range s.Checks {
			if selected[check.ID] && (check.Type != scenario.CheckHTTP || check.Target != "" && check.Target != "app") {
				return errors.New("finite workload requires read-only single-app HTTP checks")
			}
		}
	}
	if s.Diagnosis != nil && s.Diagnosis.Component != "app" {
		return errors.New("single app diagnosis component must be app")
	}
	if s.App.Image == "" && s.App.Build == nil {
		return errors.New("single app image or explicit build required; preparation pins it once")
	}
	if len(s.Faults) != 1 || s.Faults[0].Target != "app" || (s.Faults[0].Type != scenario.FaultProcessKill && s.Faults[0].Type != scenario.FaultConfigFailure) || s.Faults[0].ConfigSource() == "file" {
		return errors.New("one primary process crash or environment config fault supported")
	}
	allowed := map[string]bool{"app_metrics": true, "app_status": true, "logs": true, "http_get": true, "get_env": true, "set_env": true, "restart_app": true, "llm": true, "submit": true, "submit_diagnosis": true}
	for _, tool := range s.Agent.Tools {
		if !allowed[tool] {
			return errors.New("tool outside finite stateless contract")
		}
	}
	for _, check := range s.Checks {
		if check.Type != scenario.CheckHTTP {
			return errors.New("only independent read-only HTTP checks supported")
		}
	}
	return nil
}

type statelessExperiment struct {
	appSourceRoot string
	appSource     *sourceprep.ProjectPlan
	sourceRoot    string
	source        sourceprep.ProjectPlan
	agentImage    string
	appImage      string
	configuration map[string]string
	topology      map[string]string
	images        map[string]string
	preparationID string
}

func prepareStatelessExperiment(ctx context.Context, s *scenario.Scenario, project, identity string, budget *experiment.Ledger) (*statelessExperiment, error) {
	if err := statelessExperimentSupported(s); err != nil {
		return nil, err
	}
	root := filepath.Join(project, s.Agent.Build.Context)
	source, err := boundedExperimentSource(ctx, root)
	if err != nil {
		return nil, err
	}
	var appSource *sourceprep.ProjectPlan
	appRoot := ""
	if s.App.Build != nil {
		appRoot = filepath.Join(project, s.App.Build.Context)
		plan, e := boundedExperimentSource(ctx, appRoot)
		if e != nil {
			return nil, e
		}
		appSource = &plan
	}
	raw, err := yamlScenarioDigest(s)
	if err != nil {
		return nil, err
	}
	binding, _ := json.Marshal(struct {
		Scenario  string
		Source    string
		AppSource *sourceprep.ProjectPlan
	}{raw, source.Digest, appSource})
	hash := sha256.Sum256(binding)
	if err = budget.BindResetDigest(fmt.Sprintf("%x", hash)); err != nil {
		return nil, err
	}
	preparationID := identity + "-prepare"
	if err = budget.BeginAttempt(preparationID); err != nil {
		return nil, err
	}
	if err = budget.Step(); err != nil {
		return nil, err
	}
	remaining := budget.Remaining()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(remaining.MaxSeconds)*time.Second)
	defer cancel()
	prepared := &statelessExperiment{sourceRoot: root, source: source, preparationID: preparationID, appSourceRoot: appRoot, appSource: appSource}
	var appImage string
	if s.App.Build != nil {
		appImage, err = buildExperimentSnapshot(ctx, appRoot, *appSource, s.App.Build.Dockerfile, "korix-app:"+preparationID, preparationID)
	} else {
		appImage, err = dockercli.PrepareImage(ctx, statelessDockerExec, s.App.Image, true)
	}
	if err != nil {
		return nil, errors.Join(err, prepared.close())
	}
	prepared.appImage = appImage
	volumes, err := statelessDockerExec(ctx, "image", "inspect", "--format", `{{json .Config.Volumes}}`, appImage)
	if err != nil || (strings.TrimSpace(volumes) != "null" && strings.TrimSpace(volumes) != "{}") {
		return nil, errors.Join(errors.New("finite stateless app image must declare no volumes"), prepared.close())
	}
	image, err := buildExperimentSnapshot(ctx, root, source, s.Agent.Build.Dockerfile, "korix-agent:"+preparationID, preparationID)
	if err != nil {
		return nil, errors.Join(err, prepared.close())
	}
	prepared.agentImage = image
	return prepared, nil
}
func yamlScenarioDigest(s *scenario.Scenario) (string, error) { return experiment.ScenarioDigest(s) }
func (x *statelessExperiment) verify(ctx context.Context, backend runner.Backend, dir string) error {
	b, ok := backend.(*dockerbackend.Backend)
	if !ok {
		return errors.New("finite reset Docker backend required")
	}
	if err := sourceprep.VerifyProjectContext(ctx, x.sourceRoot, x.source); err != nil {
		return err
	}
	if x.appSource != nil {
		if err := sourceprep.VerifyProjectContext(ctx, x.appSourceRoot, *x.appSource); err != nil {
			return err
		}
	}
	images, err := b.ReadResetImages(ctx)
	if err != nil {
		return err
	}
	configuration, err := b.ReadResetConfiguration(ctx)
	if err != nil {
		return err
	}
	topology, err := b.ReadResetTopology(ctx)
	if err != nil {
		return err
	}
	// Disposable process starts fresh from immutable image. Refuse any mount,
	// including Dockerfile VOLUME, since that introduces unsupported state.
	mounts, err := b.Exec(ctx, "container", "inspect", "--format", `{{json .Mounts}}`, "korix-app-"+b.RunID)
	if err != nil || strings.TrimSpace(mounts) != "[]" {
		return errors.New("finite stateless reset refuses all app mounts")
	}
	// Do not capture a weakened first baseline as an acceptable reference.
	actual, err := b.Exec(ctx, "container", "inspect", "--format", dockercli.InvariantFormat, "korix-app-"+b.RunID)
	if err != nil {
		return err
	}
	var isolation struct {
		ReadOnly   bool   `json:"readonly"`
		Privileged bool   `json:"privileged"`
		Network    string `json:"network_mode"`
	}
	if json.Unmarshal([]byte(strings.Split(strings.TrimSpace(actual), "\n")[0]), &isolation) != nil || !isolation.ReadOnly || isolation.Privileged || isolation.Network != "korix-net-"+b.RunID {
		return errors.New("finite stateless first-baseline isolation invalid")
	}
	netRaw, err := b.Exec(ctx, "network", "inspect", "--format", dockercli.ResetNetworkFormat, "korix-net-"+b.RunID)
	if err != nil {
		return err
	}
	var network struct {
		Internal *bool `json:"internal"`
	}
	if json.Unmarshal([]byte(netRaw), &network) != nil || network.Internal == nil || !*network.Internal {
		return errors.New("finite stateless app network must be internal")
	}
	if x.images == nil {
		if images["app"] != x.appImage || images["agent"] != x.agentImage {
			return errors.New("prepared image identity changed")
		}
		x.images = images
		x.configuration = configuration
		x.topology = topology
		x.agentImage = images["agent"]
		if x.agentImage == "" {
			return errors.New("prepared agent image missing")
		}
	} else {
		same := func(a, b map[string]string) bool {
			aRaw, _ := json.Marshal(a)
			bRaw, _ := json.Marshal(b)
			return string(aRaw) == string(bRaw)
		}
		if !same(x.images, images) || !same(x.configuration, configuration) || !same(x.topology, topology) {
			return errors.New("finite stateless baseline identity changed")
		}
	}
	appDigest := ""
	if x.appSource != nil {
		appDigest = x.appSource.Digest
	}
	evidence, _ := json.MarshalIndent(map[string]any{"app_source_sha256": appDigest, "scope": "disposable stateless single app; no mounts or external dependencies; fresh process, exact images/startup configuration/selected topology", "images": images, "configuration": configuration, "topology": topology, "agent_source_sha256": x.source.Digest}, "", "  ")
	return durableEvidence(filepath.Join(dir, "stateless-reset-private.json"), append(evidence, '\n'))
}

var statelessDockerExec dockercli.Exec = dockercli.OSExec

func (x *statelessExperiment) close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := dockercli.Cleanup(ctx, statelessDockerExec, x.preparationID)
	leftovers, e := dockercli.Leftovers(ctx, statelessDockerExec, x.preparationID)
	if len(leftovers) != 0 {
		return errors.Join(err, e, errors.New("preparation resources remain"))
	}
	return errors.Join(err, e)
}

func boundedExperimentSource(ctx context.Context, root string) (sourceprep.ProjectPlan, error) {
	files := []string{}
	visited := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		visited++
		if visited > 1024 {
			return errors.New("build traversal bound exceeded")
		}

		if e != nil {
			return e
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return errors.New("build symlinks unsupported")
		}
		if d.IsDir() {
			return nil
		}
		relative, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		files = append(files, filepath.ToSlash(relative))
		if len(files) > 256 {
			return errors.New("build input bound exceeded")
		}
		return ctx.Err()
	})
	if err != nil {
		return sourceprep.ProjectPlan{}, err
	}
	source, err := sourceprep.PrepareProject(ctx, root, sourceprep.ProjectSpec{Files: files})
	if err != nil {
		return sourceprep.ProjectPlan{}, err
	}
	return source, nil
}
func buildExperimentSnapshot(ctx context.Context, root string, source sourceprep.ProjectPlan, dockerfile, tag, identity string) (string, error) {
	snapshot, err := os.MkdirTemp("", "korix-build-inputs-")
	if err != nil {
		return "", err
	}
	os.Remove(snapshot)
	defer os.RemoveAll(snapshot)
	if err = sourceprep.MaterializeProject(ctx, root, snapshot, source); err != nil {
		return "", err
	}
	args, err := dockercli.BuildArgs(identity, tag, snapshot)
	if err != nil {
		return "", err
	}
	if dockerfile != "" {
		args = append(args[:len(args)-1], "-f", filepath.Join(snapshot, dockerfile), snapshot)
	}
	if _, err = statelessDockerExec(ctx, args...); err != nil {
		return "", err
	}
	return dockercli.ImageID(ctx, statelessDockerExec, tag)
}
