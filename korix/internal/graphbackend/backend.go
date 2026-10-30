// Package graphbackend deploys policy-compiled services using controlled Docker
// argument construction. It never executes an imported compose file.
package graphbackend

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/configfile"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/pglock"
	"github.com/Pskuntal1248/korix/internal/postgresdata"
	"github.com/Pskuntal1248/korix/internal/runner"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"github.com/Pskuntal1248/korix/internal/sqliterecovery"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type Backend struct {
	freshPlan              *ackwork.Plan
	freshStarted           bool
	freshReport            *ackwork.Report
	ExpectedFreshSHA256    string
	FreshSink              func(ackwork.Event) error
	FreshWriteSink         func(ackwork.Event) error
	lockContract           *pglock.Contract
	lockHolder             *pglock.Holder
	lockAttempted          bool
	lockReleased           bool
	lockErr                error
	LockSink               func(pglock.Event) error
	postgresPlan           *postgresdata.Plan
	postgresIdentity       *postgresdata.ServerState
	postgresEvidenceError  error
	sourcePlan             *sourcerepair.Plan
	sourceDir              string
	sourceSink             func(sourcerepair.Event) error
	sourceFaultSHA         string
	ResourceReader         dockercli.Exec // fixed resource reads; bounded OS capture in production
	actionConstraintError  error
	primaryEnvWritable     bool
	helperImageID          string
	helperEvidenceError    error
	recoveryEvidenceError  error
	replayGrant            bool
	replayUsed             bool
	restoreAttempted       bool
	recoveryRestored       bool
	ReplaySink             func(ackwork.Event) error
	recoveryGrant          bool
	RecoverySink           func(sqliterecovery.Event) error
	recoveryPlan           *sqliterecovery.Plan
	recoveryHash           string
	recoveryLost           bool
	recoveryUsed           bool
	diagnosisEnabled       bool
	diagnosisSubmission    *diagnosis.Submission
	ExpectedAckSHA256      string
	ackStarted             bool
	ackPlan                *ackwork.Plan
	AckReport              *ackwork.Report
	AckSink                func(ackwork.Event) error
	envFaultValues         map[string]map[string]string
	configMissing          map[string]bool
	configFaultValues      map[string]string
	configPlan             *configfile.Plan
	configKeys             map[string]bool
	cpuFault               map[string]int64
	originalCPU            map[string]int64
	isolated               map[string]bool
	dataPlan               *dataseed.Plan
	serviceEnvKeys         map[string]map[string]bool
	ExpectedResetImages    map[string]string // optional complete controller-owned immutable image map
	Images                 []dockercli.ImageIdentity
	DataEvidence           *dataseed.Evidence
	ExpectedPostgresSHA256 string
	ExpectedDataSHA256     string
	ExpectedInputDigest    string
	RunID, ProjectDir      string
	Exec                   dockercli.Exec
	Policy                 application.Policy
	Prepared               *application.ComposePlan
	primary                *dockerbackend.Backend
	services               map[string]*dockerbackend.Backend
	order                  []string
	readiness              map[string]*scenario.Scenario
}

func NewOS(id, root string, p application.Policy) *Backend {
	return &Backend{RunID: id, ProjectDir: root, Exec: dockercli.OSExec, ResourceReader: dockercli.OSResourceRead, Policy: p}
}
func Capabilities() application.Capabilities {
	return application.Capabilities{"build.local": true, "storage.run-volume": true, "config.env": true, "http": true}
}
func Prepare(root, file string, p application.Policy) (application.ComposePlan, error) {
	var empty application.ComposePlan
	root, e := filepath.Abs(root)
	if e != nil {
		return empty, e
	}
	// Resolve the project base as well as its children. On macOS /var is a
	// symlink to /private/var; comparing a resolved child to the lexical base
	// falsely rejects a contained build. Descendant escapes remain denied.
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return empty, e
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return empty, e
	}
	defer r.Close()
	f, e := r.Open(file)
	if e != nil {
		return empty, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return empty, e
	}
	if st.Size() > 4<<20 {
		return empty, errors.New("Compose metadata exceeds4MiB adapter read budget")
	}
	input := make([]byte, st.Size())
	if _, e = f.ReadAt(input, 0); e != nil {
		return empty, e
	}
	plan, e := application.PrepareCompose(input, p, Capabilities())
	if e != nil {
		return empty, e
	}
	for i := range plan.Application.Services {
		s := &plan.Application.Services[i]
		if s.Build != nil {
			s.Build.Context = filepath.ToSlash(filepath.Join(filepath.Dir(file), s.Build.Context))
			for _, x := range []string{s.Build.Context, filepath.Join(s.Build.Context, s.Build.Dockerfile)} {
				real, e := filepath.EvalSymlinks(filepath.Join(root, x))
				if e != nil {
					return empty, e
				}
				rel, e := filepath.Rel(root, real)
				if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					return empty, errors.New("build path escapes project")
				}
			}
		}
	}
	// Recompile after resolving Compose-relative paths so fingerprint is accurate.
	plan.Application, e = application.Compile(plan.Application.Services, p, Capabilities())
	return plan, e
}
func (b *Backend) Setup(ctx context.Context, s *scenario.Scenario) error {
	if !dockercli.ValidRunID(b.RunID) || s.App.Compose == nil {
		return errors.New("graph runtime requires valid run and Compose app")
	}
	if e := scenario.RuntimeFaultCombinations(s.Faults); e != nil {
		return e
	}
	if s.Agent != nil && s.Agent.Build != nil && !b.Policy.TrustedLocalBuild {
		return errors.New("agent build requires explicit local-build trust")
	}
	if s.App.Data != nil && ((s.App.Data.Seed == nil && s.App.Data.Postgres == nil) || s.App.Data.Schema != "" || s.App.Data.Fixtures != "") {
		return errors.New("generic data commands unsupported; data adapter must be explicit")
	}
	if (s.App.Source != nil || b.sourcePlan != nil) && (s.App.Source == nil || b.sourcePlan == nil || !reflect.DeepEqual(*s.App.Source, b.sourcePlan.Config)) {
		return errors.New("graph source evidence unconfigured")
	}
	b.actionConstraintError = nil
	b.primaryEnvWritable = false
	if s.Agent != nil {
		for _, tool := range s.Agent.Tools {
			b.primaryEnvWritable = b.primaryEnvWritable || tool == "set_env"
		}
	}
	b.helperImageID = ""
	b.diagnosisEnabled = s.Diagnosis != nil
	b.diagnosisSubmission = nil
	plan, e := Prepare(b.ProjectDir, s.App.Compose.File, b.Policy)
	if e != nil {
		return e
	}
	if b.ExpectedInputDigest != "" && plan.InputDigest != b.ExpectedInputDigest {
		return errors.New("Compose changed after preflight; refusing execution")
	}
	if b.ExpectedResetImages != nil {
		expectedCount := len(plan.Application.Services) + 1
		if s.Agent != nil && s.Agent.Build != nil {
			expectedCount++
		}
		if len(b.ExpectedResetImages) != expectedCount {
			return errors.New("complete reset image inventory required")
		}
		for _, service := range plan.Application.Services {
			if b.ExpectedResetImages["service-"+service.ID] == "" {
				return errors.New("reset service image missing")
			}
		}
		if s.Agent != nil && s.Agent.Build != nil && b.ExpectedResetImages["agent"] == "" {
			return errors.New("reset agent image missing")
		}
	}
	var dataPlan *dataseed.Plan
	b.lockContract = nil
	b.lockHolder = nil
	b.lockAttempted = false
	b.lockReleased = false
	b.lockErr = nil
	b.postgresPlan = nil
	b.postgresIdentity = nil
	b.postgresEvidenceError = nil
	if s.App.Data != nil && s.App.Data.Postgres != nil {
		if s.App.Data.Seed != nil || s.App.Data.Recovery != nil {
			return errors.New("unsupported PostgreSQL data combination")
		}
		p, e := postgresdata.Prepare(b.ProjectDir, *s.App.Data.Postgres, plan, s.App.Compose.Service)
		if e != nil {
			return e
		}
		if b.ExpectedPostgresSHA256 != "" && b.ExpectedPostgresSHA256 != p.FixtureSHA256 {
			return errors.New("PostgreSQL fixture changed after admission")
		}
		b.postgresPlan = &p
	}
	if s.App.Data != nil && s.App.Data.Seed != nil {
		p, e := dataseed.Prepare(b.ProjectDir, *s.App.Data.Seed, plan)
		if e != nil {
			return e
		}
		if b.ExpectedDataSHA256 != "" && b.ExpectedDataSHA256 != p.FixtureSHA256 {
			return errors.New("fixture changed after admission")
		}
		dataPlan = &p
	}
	b.recoveryEvidenceError = nil
	b.replayGrant = false
	b.replayUsed = false
	b.recoveryRestored = false
	b.restoreAttempted = false
	b.recoveryPlan = nil
	b.recoveryHash = ""
	b.recoveryLost = false
	b.recoveryUsed = false
	if s.App.Data != nil && s.App.Data.Recovery != nil {
		if dataPlan == nil {
			return errors.New("recovery requires seed")
		}
		p, e := sqliterecovery.Prepare(*s.App.Data.Recovery, plan, *dataPlan)
		if e != nil {
			return e
		}
		if s.App.Config != nil && p.Config.Volume == s.App.Config.Volume {
			return errors.New("separate archive/config volumes required")
		}
		if b.RecoverySink == nil {
			return errors.New("recovery requires durable evidence sink")
		}
		b.recoveryPlan = &p
	}
	definitions := map[string]application.Service{}
	for _, x := range plan.Application.Services {
		if x.ReadinessType != "tcp" && (!strings.HasPrefix(x.ReadinessPath, "/") || strings.HasPrefix(x.ReadinessPath, "//")) {
			return fmt.Errorf("service %s requires explicit HTTP or TCP readiness", x.ID)
		}
		if x.Port < 1 {
			return fmt.Errorf("service %s needs explicit exposed readiness port in this adapter", x.ID)
		}
		definitions[x.ID] = x
	}

	if s.Agent != nil {
		for _, id := range s.Agent.AllowedServices {
			if _, ok := definitions[id]; !ok {
				return errors.New("agent service scope outside graph")
			}
		}
	}
	for _, f := range s.Faults {
		if _, ok := definitions[f.Target]; !ok {
			return errors.New("fault target missing from graph")
		}
		if f.Type == scenario.FaultPostgresLock {
			if s.Stability == nil || s.Stability.Samples < 5 || s.Stability.Interval.Duration < 2*time.Second || time.Duration(s.Stability.Samples-1)*s.Stability.Interval.Duration < 8*time.Second {
				return errors.New("lock requires sustained observation across at least8s")
			}
			if b.postgresPlan == nil || f.Target != b.postgresPlan.Config.Service || len(s.Faults) != 1 || len(f.Params) != 1 || b.LockSink == nil || s.App.Data.Acknowledged != nil && s.App.Data.Acknowledged.Timing != "" || s.App.Data.Fresh != nil && s.App.Data.Acknowledged == nil || s.Limits.Agent.Duration <= 0 || s.Limits.Agent.Duration > 90*time.Second || s.Limits.Grade.Duration <= 0 || s.Limits.Grade.Duration > 30*time.Second {
				return errors.New("lock fault requires PG and durable sink")
			}
			contract := pglock.Contract{Run: b.RunID, Table: f.Params["table"]}
			if e := contract.Validate(b.postgresPlan.Prepared); e != nil {
				return e
			}
			if len(b.postgresPlan.Prepared.Fixture.Tables) < 2 {
				return errors.New("lock needs unaffected declared table")
			}
			b.lockContract = &contract
			continue
		}
		if f.Type == scenario.FaultSQLiteTableLoss {
			if b.recoveryPlan == nil || f.Target != b.recoveryPlan.Config.Service || f.Target == s.App.Compose.Service || len(f.Params) != 0 || len(s.Faults) != 1 {
				return errors.New("table-loss outside recovery declaration")
			}
			continue
		}
		if f.Type == scenario.FaultSourceOverlay {
			if b.sourcePlan == nil || f.Target != b.sourcePlan.Config.Service || !b.sourcePlan.Allows(f.Params["file"]) || len(s.Faults) != 1 {
				return errors.New("source fault outside fixed service contract")
			}
			continue
		}
		if f.Type == scenario.FaultCPUQuota {
			n, e := scenario.CPUQuota(f)
			if e != nil || f.Target == s.App.Compose.Service || n >= int64(definitions[f.Target].Resources.CPU*1e9) {
				return errors.New("CPU fault must reduce declared dependency quota")
			}
		}
		if f.Type == scenario.FaultNetworkIsolation && (f.Target == s.App.Compose.Service || len(f.Params) != 0) {
			return errors.New("isolation requires nonprimary target and no params")
		}
		if f.Type == scenario.FaultConfigKeyMissing {
			if s.App.Config == nil || s.App.Config.Service != f.Target || len(f.Params) != 1 {
				return errors.New("missing key fault outside declared config")
			}
			if _, ok := s.App.Config.Values[f.Params["key"]]; !ok {
				return errors.New("missing key undeclared")
			}
			continue
		}
		if f.Type == scenario.FaultConfigFailure && f.ConfigSource() == "file" {
			if s.App.Config == nil || s.App.Config.Service != f.Target || f.Params["file"] != "declared-json" {
				return errors.New("file fault outside declared JSON config")
			}
			if application.ValidateEnvironment(map[string]string{f.Params["key"]: f.Params["value"]}) != nil {
				return errors.New("file fault key/value outside scope")
			}
			if _, ok := s.App.Config.Values[f.Params["key"]]; !ok {
				return errors.New("file key undeclared")
			}
			continue
		}
		if f.Type != scenario.FaultCPUQuota && f.Type != scenario.FaultNetworkIsolation && f.Type != scenario.FaultProcessKill && (f.Type != scenario.FaultConfigFailure || f.ConfigSource() != "env") {
			return errors.New("graph supports declared config-env and process-kill faults")
		}
	}
	for _, c := range s.Checks {
		if c.Target != "" && c.Type == scenario.CheckHTTP && definitions[c.Target].ReadinessType == "tcp" {
			return errors.New("HTTP hidden check cannot target TCP-only dependency")
		}
		if c.Target != "" {
			if _, ok := definitions[c.Target]; !ok {
				return fmt.Errorf("hidden check target %s missing from graph", c.Target)
			}
		}
	}
	if s.Diagnosis != nil {
		if _, ok := definitions[s.Diagnosis.Component]; !ok {
			return errors.New("diagnosis expected component outside graph")
		}
	}
	primary := s.App.Compose.Service
	if _, ok := definitions[primary]; !ok {
		return errors.New("primary service missing from graph")
	}
	if definitions[primary].ReadinessType == "tcp" {
		return errors.New("primary API requires HTTP readiness")
	}
	if definitions[primary].Port != s.App.Compose.Port {
		return errors.New("primary port mismatch")
	}
	b.serviceEnvKeys = map[string]map[string]bool{}
	if s.Agent != nil {
		for id, keys := range s.Agent.ServiceEnvKeys {
			allowed := false
			for _, declared := range s.Agent.AllowedServices {
				allowed = allowed || declared == id
			}
			if !allowed {
				return errors.New("service config requires allowed service")
			}
			if _, ok := definitions[id]; !ok {
				return errors.New("service env scope outside graph")
			}
			b.serviceEnvKeys[id] = map[string]bool{}
			for _, key := range keys {
				b.serviceEnvKeys[id][key] = true
			}
		}
	}
	b.freshPlan = nil
	b.freshStarted = false
	b.freshReport = nil
	b.ackPlan = nil
	if s.App.Data != nil && s.App.Data.Acknowledged != nil {
		if (dataPlan == nil && b.postgresPlan == nil) || b.AckSink == nil {
			return errors.New("ack work needs seed and durable receipt sink")
		}
		var p ackwork.Plan
		var e error
		if b.postgresPlan != nil {
			p, e = ackwork.PreparePostgres(b.ProjectDir, *s.App.Data.Acknowledged, b.postgresPlan.Prepared, b.postgresPlan.Config.VerificationPolicy)
		} else {
			p, e = ackwork.Prepare(b.ProjectDir, *s.App.Data.Acknowledged, *dataPlan)
		}
		if e != nil {
			return e
		}
		if b.ExpectedAckSHA256 != "" && p.SHA256 != b.ExpectedAckSHA256 {
			return errors.New("ack fixture changed after admission")
		}
		dataService := ""
		if b.postgresPlan != nil {
			dataService = b.postgresPlan.Config.Service
		} else if dataPlan != nil {
			dataService = dataPlan.Config.Service
		}
		restartData := false
		for _, id := range s.RestartProbe {
			restartData = restartData || id == dataService
		}
		if p.Config.Timing == "after-repair" && b.FreshSink == nil {
			return errors.New("fresh workflow durable sink required")
		}
		if p.Config.Timing == "after-repair" && (s.Mode == scenario.ModeResilience || !restartData || b.recoveryPlan != nil) {
			return errors.New("fresh work requires repair and restart without recovery")
		}
		if p.Config.Timing == "after-fault" && b.recoveryPlan != nil {
			return errors.New("fault-time work incompatible with recovery")
		}
		b.ackPlan = &p
		b.ackStarted = false
	}
	if s.App.Data != nil && s.App.Data.Fresh != nil {
		if b.postgresPlan == nil || b.ackPlan == nil || b.ackPlan.Config.Timing == "after-repair" || b.FreshSink == nil || b.FreshWriteSink == nil || s.Mode == scenario.ModeResilience || s.App.Data.Fresh.IntervalMS != 0 || s.App.Data.Fresh.Timing != "after-repair" || b.recoveryPlan != nil {
			return errors.New("fresh continuity unavailable")
		}
		p, e := ackwork.PreparePostgres(b.ProjectDir, *s.App.Data.Fresh, b.ackPlan.Combined, b.postgresPlan.Config.VerificationPolicy)
		if e != nil {
			return e
		}
		if b.ExpectedFreshSHA256 != "" && p.SHA256 != b.ExpectedFreshSHA256 {
			return errors.New("fresh fixture changed after admission")
		}
		restart := false
		for _, id := range s.RestartProbe {
			restart = restart || id == b.postgresPlan.Config.Service
		}
		if !restart {
			return errors.New("fresh requires data restart")
		}
		b.freshPlan = &p
	}
	var configPlan *configfile.Plan
	if s.App.Config != nil {
		p, e := configfile.Prepare(*s.App.Config, plan)
		if e != nil {
			return e
		}
		if (dataPlan != nil && dataPlan.Config.Volume == p.Config.Volume) || (b.postgresPlan != nil && b.postgresPlan.Config.Volume == p.Config.Volume) {
			return errors.New("separate config/data volumes required")
		}
		configPlan = &p
	}
	b.configKeys = map[string]bool{}
	if s.Agent != nil {
		for service, keys := range s.Agent.ServiceConfigKeys {
			allowed := false
			for _, id := range s.Agent.AllowedServices {
				allowed = allowed || id == service
			}
			if !allowed || configPlan == nil || service != configPlan.Config.Service {
				return errors.New("config grant outside declaration")
			}
			for _, key := range keys {
				if _, ok := configPlan.Config.Values[key]; !ok {
					return errors.New("config key undeclared")
				}
				b.configKeys[key] = true
			}
		}
	}
	b.recoveryGrant = false
	if b.recoveryPlan != nil && b.recoveryPlan.Config.Snapshot == "before-acknowledged" && (b.ackPlan == nil || b.ReplaySink == nil) {
		return errors.New("stale snapshot needs declared acknowledged work and durable replay sink")
	}
	if s.Agent != nil {
		for _, tool := range s.Agent.Tools {
			if tool == "replay_acknowledged_work" {
				if b.recoveryPlan == nil || b.recoveryPlan.Config.Snapshot != "before-acknowledged" {
					return errors.New("replay outside stale recovery")
				}
				allowed := false
				for _, id := range s.Agent.AllowedServices {
					allowed = allowed || id == b.recoveryPlan.Config.Service
				}
				if !allowed {
					return errors.New("replay service not allowed")
				}
				b.replayGrant = true
			}
			if tool == "restore_sqlite_backup" {
				allowed := false
				for _, id := range s.Agent.AllowedServices {
					allowed = allowed || (b.recoveryPlan != nil && id == b.recoveryPlan.Config.Service)
				}
				if !allowed {
					return errors.New("restore tool outside declared recovery service")
				}
				b.recoveryGrant = true
			}
		}
	}
	// Prepare helper only after every declaration/path check. Failed image
	// preparation must not be mistaken for a successful seed.
	if dataPlan != nil {
		b.DataEvidence = &dataseed.Evidence{FixtureSHA256: dataPlan.FixtureSHA256, Rows: dataPlan.Rows}
	}
	if expected := b.ExpectedResetImages; expected != nil {
		if expected["helper"] == "" {
			return errors.New("complete reset helper image required")
		}
		id, e := dockercli.ImageID(ctx, b.Exec, expected["helper"])
		if e != nil || id != expected["helper"] {
			return errors.New("pinned reset helper image unavailable")
		}
		b.helperImageID = id
	}
	b.helperEvidenceError = nil
	if b.ExpectedResetImages == nil {
		id, e := dockercli.PrepareImage(ctx, b.Exec, fixedHelperReference, true)
		if e != nil {
			return fmt.Errorf("prepare controller helper: %w", e)
		}
		b.helperImageID = id
	}
	// No mutation until whole-graph policy/path checks succeeded.
	b.Prepared = &plan
	b.services = map[string]*dockerbackend.Backend{}
	b.readiness = map[string]*scenario.Scenario{}
	b.order = nil
	b.isolated = map[string]bool{}
	b.cpuFault = map[string]int64{}
	b.originalCPU = map[string]int64{}
	for _, d := range definitions {
		b.originalCPU[d.ID] = int64(d.Resources.CPU * 1e9)
	}
	control := "korix-control-" + b.RunID
	controlArgs, e := dockercli.NetworkCreateArgs(b.RunID, control)
	if e != nil {
		return e
	}
	if _, e = b.Exec(ctx, controlArgs...); e != nil {
		return e
	}
	net := "korix-net-" + b.RunID
	args, e := dockercli.NetworkCreateArgs(b.RunID, net)
	if e != nil {
		return e
	}
	args = append(args[:len(args)-1], "--internal", net)
	if _, e = b.Exec(ctx, args...); e != nil {
		return e
	}
	seenVolumes := map[string]bool{}
	for _, mounts := range plan.Mounts {
		for _, m := range mounts {
			if !seenVolumes[m.Volume] {
				name := "korix-" + b.RunID + "-" + m.Volume
				if _, e = b.Exec(ctx, "volume", "create", "--label", dockercli.LabelRun+"="+b.RunID, "--label", dockercli.LabelManaged+"=true", name); e != nil {
					return e
				}
				seenVolumes[m.Volume] = true
			}
		}
	}
	if dataPlan != nil {
		b.dataPlan = dataPlan
		evidence, e := b.seedData(ctx, *dataPlan)
		b.DataEvidence = &evidence
		if e != nil {
			return e
		}
	}
	b.configPlan = configPlan
	b.configFaultValues = map[string]string{}
	b.configMissing = map[string]bool{}
	b.envFaultValues = map[string]map[string]string{}
	if configPlan != nil {
		if _, e := b.configOperation(ctx, "seed", "", ""); e != nil {
			return e
		}
	}
	var start func(string) error
	start = func(id string) error {
		if b.services[id] != nil {
			return nil
		}
		d := definitions[id]
		for _, dep := range d.DependsOn {
			if e := start(dep); e != nil {
				return e
			}
		}
		relayAddr, e := b.startRelay(ctx, control, net, d)
		if e != nil {
			return e
		}
		be := &dockerbackend.Backend{InitialCommand: d.Command, InitialEnv: d.Environment, PortResolver: func(context.Context) (string, error) { return relayAddr, nil }, RunID: b.RunID, ProjectDir: b.ProjectDir, Exec: b.Exec, NetworkOverride: net, ServiceID: id, MemoryMB: int(d.Resources.MemoryMiB), CPUQuota: strconv.FormatFloat(d.Resources.CPU, 'f', -1, 64), PIDs: d.Resources.PIDs, TmpfsMiB: d.Resources.TmpfsMiB}
		if b.ExpectedResetImages != nil {
			be.ExpectedAppImage = b.ExpectedResetImages["service-"+id]
			if id == primary {
				be.ExpectedAgentImage = b.ExpectedResetImages["agent"]
			}
		}
		if d.ReadinessType == "tcp" {
			be.TCPProbe = func(c context.Context) error { return b.probeTCPService(c, id, d.Port) }
		}
		for _, m := range plan.Mounts[id] {
			be.Volumes = append(be.Volumes, dockercli.VolumeMount{Name: "korix-" + b.RunID + "-" + m.Volume, Target: m.Target, ReadOnly: m.ReadOnly, NoCopy: true})
		}
		local := *s
		local.App = scenario.App{Image: d.Image, Port: d.Port, Health: scenario.Health{Path: d.ReadinessPath, TCP: d.ReadinessType == "tcp"}}
		if b.postgresPlan != nil && id == b.postgresPlan.Config.Service {
			local.App.WritablePaths = []string{"/var/run/postgresql"}
		}
		if d.Build != nil {
			local.App.Image = ""
			local.App.Port = 0
			local.App.Build = &scenario.Build{Context: d.Build.Context, Dockerfile: d.Build.Dockerfile, Port: d.Port}
		}
		if b.sourcePlan != nil && id == b.sourcePlan.Config.Service {
			local.App.Source = &b.sourcePlan.Config
			if e := be.ConfigureSource(*b.sourcePlan, b.sourceDir, b.sourceSink); e != nil {
				return e
			}
			be.PinSourceFault(b.sourceFaultSHA)
		}
		if id != primary {
			local.Agent = nil
		} else {
			local.App.Health = s.App.Health
		}
		b.readiness[id] = &local
		b.services[id] = be
		b.order = append(b.order, id)
		if id == primary {
			b.primary = be
		}
		if e := be.Setup(ctx, &local); e != nil {
			return fmt.Errorf("service %s: %w", id, e)
		}
		if e := be.WaitHealthy(ctx, &local); e != nil {
			return fmt.Errorf("service %s baseline readiness: %w", id, e)
		}
		if b.postgresPlan != nil && id == b.postgresPlan.Config.Service {
			if e := b.seedPostgres(ctx); e != nil {
				return e
			}
		}
		return nil
	}
	for _, d := range plan.Application.Services {
		if e := start(d.ID); e != nil {
			return e
		}
	}
	return nil
}
func (b *Backend) WaitHealthy(c context.Context, s *scenario.Scenario) error {
	if b.primary == nil {
		return errors.New("not set up")
	}
	return b.primary.WaitHealthy(c, s)
}
func (b *Backend) Inject(c context.Context, f scenario.Fault) (runner.Injection, error) {
	if f.Type == scenario.FaultPostgresLock {
		return b.injectPostgresLock(c, f)
	}
	if f.Type == scenario.FaultSQLiteTableLoss {
		return b.injectTableLoss(c, f)
	}
	if f.Type == scenario.FaultConfigKeyMissing {
		v := runner.Injection{FaultID: f.ID}
		if b.configPlan == nil || f.Target != b.configPlan.Config.Service || len(f.Params) != 1 {
			return v, errors.New("missing key outside declaration")
		}
		key := f.Params["key"]
		if _, ok := b.configPlan.Config.Values[key]; !ok || b.configMissing[key] {
			return v, errors.New("missing key undeclared or already injected")
		}
		if e := b.verifyConfigProjection(c, true); e != nil {
			return v, e
		}
		before, e := b.configOperation(c, "read", "", "")
		if e != nil {
			return v, e
		}
		if _, exists := before[key]; !exists {
			return v, errors.New("selected original key absent")
		}
		values, e := b.configOperation(c, "remove", key, "")
		if e != nil {
			return v, e
		}
		_, exists := values[key]
		v.Applied = !exists
		if v.Applied {
			b.configMissing[key] = true
		}
		v.Evidence = "declared non-secret JSON key removed and absence read back"
		return v, nil
	}

	if f.Type == scenario.FaultConfigFailure && f.ConfigSource() == "file" {
		v := runner.Injection{FaultID: f.ID}
		if b.configPlan == nil || f.Target != b.configPlan.Config.Service || f.Params["file"] != "declared-json" {
			return v, errors.New("file fault outside declaration")
		}
		key, value := f.Params["key"], f.Params["value"]
		original, exists := b.configPlan.Config.Values[key]
		_, alreadyInjected := b.configFaultValues[key]
		if !exists || original == value || alreadyInjected || b.configMissing[key] {
			return v, errors.New("file fault must change declared key once")
		}
		before, e := b.configOperation(c, "read", "", "")
		if e != nil {
			return v, e
		}
		for k, want := range b.configPlan.Config.Values {
			if injected, ok := b.configFaultValues[k]; ok {
				want = injected
			}
			if before[k] != want {
				return v, errors.New("pre-injection JSON config mismatch")
			}
		}
		values, e := b.configOperation(c, "set", key, value)
		if e != nil {
			return v, e
		}
		v.Applied = values[key] == value
		if v.Applied {
			b.configFaultValues[key] = value
		}
		v.Evidence = "declared JSON config key matches injected value; value withheld"
		return v, nil
	}
	if f.Type == scenario.FaultCPUQuota {
		return b.injectCPU(c, f)
	}
	if f.Type == scenario.FaultNetworkIsolation {
		return b.isolate(c, f)
	}
	be := b.services[f.Target]
	if be == nil {
		return runner.Injection{}, errors.New("unknown service")
	}
	inj, e := be.Inject(c, f)
	if e != nil {
		return inj, e
	}
	if inj.Applied && f.Type == scenario.FaultConfigFailure {
		if b.envFaultValues[f.Target] == nil {
			b.envFaultValues[f.Target] = map[string]string{}
		}
		b.envFaultValues[f.Target][f.Params["key"]] = f.Params["value"]
		// Fault injection need not recover readiness: making readiness fail
		// can be the intended symptom. Only settle the recreation gap.
		if e = be.WaitFaultSettled(c, b.readiness[f.Target]); e != nil {
			return inj, e
		}
	}
	return inj, nil
}
func (b *Backend) CheckEnv() *checks.Env {
	if b.primary == nil {
		return nil
	}
	env := b.primary.CheckEnv()
	env.Resolve = func(id string) (*checks.Env, error) {
		service := b.services[id]
		if service == nil {
			return nil, errors.New("service outside prepared graph")
		}
		return service.CheckEnv(), nil
	}
	return env
}
func (b *Backend) Teardown(c context.Context) error {
	be := &dockerbackend.Backend{RunID: b.RunID, Exec: b.Exec}
	return be.Teardown(c)
}
func (b *Backend) AgentImage() string {
	if b.primary == nil {
		return ""
	}
	return b.primary.AgentImage()
}
func (b *Backend) Env(c context.Context) (map[string]string, error) {
	if b.primary == nil {
		return nil, errors.New("not set up")
	}
	return b.primary.Env(c)
}
func (b *Backend) SetEnv(c context.Context, k, v string) (string, error) {
	if b.primary == nil {
		return "", errors.New("not set up")
	}
	note, e := b.primary.SetEnv(c, k, v)
	if e != nil {
		return "", e
	}
	for id, be := range b.services {
		if be == b.primary {
			if e = be.WaitHealthy(c, b.readiness[id]); e != nil {
				return "", fmt.Errorf("service %s post-repair readiness: %w", id, e)
			}
			break
		}
	}
	return note, nil
}
func (b *Backend) HTTPGet(c context.Context, p string) (string, error) {
	if b.primary == nil {
		return "", errors.New("not set up")
	}
	return b.primary.HTTPGet(c, p)
}

func (b *Backend) RestartApp(c context.Context) (string, error) {
	if b.primary == nil {
		return "", errors.New("not set up")
	}
	note, e := b.primary.RestartApp(c)
	if e != nil {
		return "", e
	}
	for id, be := range b.services {
		if be == b.primary {
			if e = be.WaitHealthy(c, b.readiness[id]); e != nil {
				return "", e
			}
			break
		}
	}
	return note, nil
}

func (b *Backend) RuntimeImages() []dockercli.ImageIdentity {
	out := append([]dockercli.ImageIdentity(nil), b.Images...)
	for _, id := range b.order {
		out = append(out, b.services[id].RuntimeImages()...)
	}
	return out
}

func (b *Backend) SubmitDiagnosis(c context.Context, component, cause string) error {
	if c.Err() != nil {
		return c.Err()
	}
	if !b.diagnosisEnabled || b.services[component] == nil {
		return errors.New("diagnosis outside declared graph")
	}
	if e := diagnosis.Valid(component, cause); e != nil {
		return e
	}
	if b.diagnosisSubmission != nil {
		return errors.New("diagnosis already submitted")
	}
	b.diagnosisSubmission = &diagnosis.Submission{Component: component, Cause: cause}
	return nil
}
func (b *Backend) DiagnosisSubmission() *diagnosis.Submission {
	if b.diagnosisSubmission == nil {
		return nil
	}
	copy := *b.diagnosisSubmission
	return &copy
}
