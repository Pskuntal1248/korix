//go:build realmodel

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"go.yaml.in/yaml/v3"
)

// This is deliberately excluded from normal check/dockerlive targets. It makes
// paid external requests and builds trusted local Dockerfiles. The config must
// carry a separately reviewed, single-use operator grant and lifetime key cap.
func TestLiveFlaskrRealModelAPI(t *testing.T) {
	if os.Getenv("KORIX_REAL_MODEL_APPROVED") != "yes" {
		t.Skip("explicit reviewed paid-run configuration required")
	}
	configPath := os.Getenv("KORIX_REAL_MODEL_CONFIG")
	history := os.Getenv("KORIX_REAL_MODEL_HISTORY")
	if configPath == "" || history == "" || !filepath.IsAbs(history) {
		t.Fatal("absolute durable history and operator config required")
	}
	cfg, e := loadServerConfig(configPath)
	if e != nil {
		t.Fatal(e)
	}
	if len(cfg.Projects) != 1 || len(cfg.Experiments) != 0 || cfg.Projects[0].ID != "flaskr" || cfg.Projects[0].ModelApproval == nil {
		t.Fatal("one fixed Flaskr model project required")
	}
	project := cfg.Projects[0]
	originalSource, e := os.ReadFile(filepath.Join(project.Project, "app/flaskr/blog.py"))
	if e != nil {
		t.Fatal(e)
	}
	sourceSHA := sha256.Sum256(originalSource)
	// The gate consumes the emitted repo-derived experiment profile, not
	// the hand-authored fixture: setup and candidates are inferred from
	// the repository, the operator confirms the authored experiment fields,
	// and the approved grant must match the emitted profile.
	parsed := emittedFlaskrProfile(t, project.Project)
	profile, e := yaml.Marshal(parsed)
	if e != nil {
		t.Fatal(e)
	}
	// The measured-policy artifact produced on this execution machine is
	// required: the operator runtime policy must declare scored admission
	// and the compile path fails closed while the artifact is absent,
	// stale or bound to a different host/setup.
	if project.Policy == "" {
		t.Fatal("the gate requires the operator runtime policy with scored admission referencing the measured-profile artifact")
	}
	pol, e := admission.LoadPolicy(project.Policy)
	if e != nil || pol.Scored == nil {
		t.Fatal("the gate requires a scored-admission policy: no unmeasured real-model run")
	}
	if e = project.ModelApproval.match("flaskr", parsed, time.Now()); e != nil {
		t.Fatal(e)
	}
	// Persist a fresh private history. Never delete history/claims or retry a run.
	st, e := runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { st.Close() }()
	svc, e := execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	makeAPI := func() *localapi.Server {
		a := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "local-test-only", Execute: map[string]execution.Execute{}}
		if e := configureOnboarding(a, cfg.Projects, history); e != nil {
			t.Fatal(e)
		}
		return a
	}
	api := makeAPI()
	request := func(method, path string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer local-test-only")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/v1/projects", "/v1/projects/flaskr/discovery"} {
		if w := request("GET", path, nil); w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	w := request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: "flaskr", ProfileYAML: string(profile)})
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var reg localapi.Registration
	if e = json.Unmarshal(w.Body.Bytes(), &reg); e != nil {
		t.Fatal(e)
	}
	w = request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: reg.Experiment.ID})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var row runstore.Record
	if e = json.Unmarshal(w.Body.Bytes(), &row); e != nil {
		t.Fatal(e)
	}
	t.Logf("durable run %s history %s; no automatic retry", row.ID, history)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	if e = svc.Wait(ctx); e != nil {
		t.Fatal(e)
	}
	// Reopen history before reading the verdict/export, not merely in-memory state.
	if e = st.Close(); e != nil {
		t.Fatal(e)
	}
	st, e = runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	svc, e = execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	api = makeAPI()
	row, e = st.Get(row.ID)
	if e != nil {
		t.Fatal(e)
	}
	if row.State != "passed" || row.Cleanup != "complete" {
		t.Fatalf("run %s: state=%s cleanup=%s; inspect durable history, do not rerun", row.ID, row.State, row.Cleanup)
	}
	w = request("GET", "/v1/runs/"+row.ID+"/export", nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var export localapi.HistoryExport
	if e = json.Unmarshal(w.Body.Bytes(), &export); e != nil {
		t.Fatal(e)
	}
	var result struct {
		Passed bool `json:"passed"`
		Fault  bool `json:"fault_manifested"`
		Repair bool `json:"repair_passed"`
		Usage  struct {
			Calls    int     `json:"calls"`
			Cost     float64 `json:"provider_reported_usd"`
			Complete bool    `json:"cost_complete"`
		} `json:"model_usage"`
		Runtime struct {
			Checked bool `json:"checked"`
			Passed  bool `json:"passed"`
		} `json:"runtime_invariants"`
		Source struct {
			Snapshot    bool `json:"snapshot"`
			Builds      int  `json:"builds"`
			Deployments int  `json:"deployments"`
			Confirmed   bool `json:"last_deployment_confirmed"`
			Failed      bool `json:"evidence_failed"`
		} `json:"source_repair"`
	}
	if e = json.Unmarshal(export.Run.Result, &result); e != nil {
		t.Fatal(e)
	}
	if !result.Passed || !result.Fault || !result.Repair || result.Usage.Calls < 1 || !result.Usage.Complete || result.Usage.Cost > project.ModelApproval.MaxRunUSD || !result.Runtime.Checked || !result.Runtime.Passed || !result.Source.Snapshot || result.Source.Builds < 2 || result.Source.Deployments < 2 || !result.Source.Confirmed || result.Source.Failed {
		t.Fatalf("independent verdict/model/source/runtime incomplete: %+v", result)
	}
	if !export.Coverage.Terminal || !export.Coverage.ResultAvailable || export.Coverage.Cleanup != "complete" {
		t.Fatal(export.Coverage)
	}
	// A second independently issued daemon read verifies run-labeled resources
	// are absent. Do not delete anything if this check fails.
	for _, kind := range []string{"container", "network", "volume"} {
		out, e := exec.Command("docker", kind, "ls", "-q", "--filter", "label=korix.run="+row.ID).CombinedOutput()
		if e != nil || strings.TrimSpace(string(out)) != "" {
			t.Fatalf("independent cleanup %s check failed: %v %s", kind, e, out)
		}
	}
	originalAfter, e := os.ReadFile(filepath.Join(project.Project, "app/flaskr/blog.py"))
	if e != nil || sha256.Sum256(originalAfter) != sourceSHA {
		t.Fatal("original project source mutated", e)
	}
	path := filepath.Join(history, row.ID+"-safe-export.json")
	if e = os.WriteFile(path, w.Body.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	t.Logf("PASS actual Docker + external model + API discover/register/start/result/export/reopen; calls=%d provider-reported USD=%g; safe export %s. Synthetic rows reseeded per rebuild, NOT persistent data durability proof.", result.Usage.Calls, result.Usage.Cost, path)
}
