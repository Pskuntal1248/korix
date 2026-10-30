package main

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"go.yaml.in/yaml/v3"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/scenario"
)

func approvalFixture(t *testing.T) (modelApproval, onboarding.Profile, time.Time) {
	isolatedUserConfig(t)
	t.Helper()
	now := time.Date(2026, 10, 28, 18, 0, 0, 0, time.UTC)
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: "public-flaskr", Agent: &scenario.Agent{Tools: []string{"http_get", "read_source", "write_source", "rebuild_app", "submit"}, Task: "Fix the failed blog operation without changing unrelated behavior."}}
	digest, e := modelProfileSHA(p)
	if e != nil {
		t.Fatal(e)
	}
	return modelApproval{ID: "flaskr-first", ProjectID: "flaskr", ProfileSHA256: digest, ExpiresAt: now.Add(time.Hour).Format(time.RFC3339), EnvFile: "/private/local/.env", Model: "qwen/qwen3-coder-30b-a3b-instruct", Provider: "siliconflow/fp8", MaxCalls: 10, MaxTokens: 2048, InPricePerM: .07, OutPricePerM: .28, MaxRunUSD: .05}, p, now
}
func TestModelApprovalProfileBoundAndFailClosed(t *testing.T) {
	a, p, now := approvalFixture(t)
	if e := a.match("flaskr", p, now); e != nil {
		t.Fatal(e)
	}
	p.Agent.Task += " changed"
	if a.match("flaskr", p, now) == nil {
		t.Fatal("changed task accepted")
	}
	a, p, now = approvalFixture(t)
	if a.match("other", p, now) == nil {
		t.Fatal("other project accepted")
	}
	p.Agent.LLM = &scenario.AgentLLM{Model: "browser-selected"}
	if a.match("flaskr", p, now) == nil {
		t.Fatal("browser model override accepted")
	}
	for _, mutate := range []func(*modelApproval){func(a *modelApproval) { a.ID = "../escape" }, func(a *modelApproval) { a.EnvFile = ".env" }, func(a *modelApproval) { a.ExpiresAt = now.Format(time.RFC3339) }, func(a *modelApproval) { a.ExpiresAt = now.Add(25 * time.Hour).Format(time.RFC3339) }, func(a *modelApproval) { a.MaxCalls = 11 }, func(a *modelApproval) { a.MaxTokens = 0 }, func(a *modelApproval) { a.MaxRunUSD = .051 }, func(a *modelApproval) { a.InPricePerM = 0 }, func(a *modelApproval) { a.MaxRunUSD = math.NaN() }, func(a *modelApproval) { a.OutPricePerM = math.Inf(1) }, func(a *modelApproval) { a.Provider = "" }} {
		b := a
		mutate(&b)
		if b.validate(now) == nil {
			t.Fatal("invalid approval accepted", b.ID)
		}
	}
}
func TestModelApprovalClaimSingleUseAndRestart(t *testing.T) {
	a, _, now := approvalFixture(t)
	history := t.TempDir()
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if claimModelAttempt(history, a, "run-fixed-attempt", now) == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if success != 1 {
		t.Fatal("concurrent claims", success)
	}
	if claimModelAttempt(history, a, "run-after-restart", now) == nil {
		t.Fatal("restart spent twice")
	}
	a.Model = "different/model"
	if claimModelAttempt(history, a, "run-changed-config", now) == nil {
		t.Fatal("changed config reset approval")
	}
	path := filepath.Join(history, ".model-attempts", a.ID+".json")
	b, e := os.ReadFile(path)
	if e != nil || strings.Contains(string(b), ".env") || strings.Contains(string(b), "qwen") {
		t.Fatal("claim includes private config", e)
	}
	st, e := os.Stat(path)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("claim permissions", e)
	}
}
func TestModelApprovalClaimRejectsUnsafeStore(t *testing.T) {
	a, _, now := approvalFixture(t)
	history := t.TempDir()
	outside := t.TempDir()
	if e := os.Symlink(outside, filepath.Join(history, ".model-attempts")); e != nil {
		t.Fatal(e)
	}
	if claimModelAttempt(history, a, "run-owned", now) == nil {
		t.Fatal("symlink store accepted")
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatal("wrote outside history")
	}
}

func TestOperatorApprovedModelRegistrationFailsBeforeClaim(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "")
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "app"), 0700)
	os.Mkdir(filepath.Join(root, "agent"), 0700)
	os.WriteFile(filepath.Join(root, "app", "Dockerfile"), []byte("FROM scratch\n"), 0600)
	os.WriteFile(filepath.Join(root, "agent", "Dockerfile"), []byte("FROM scratch\n"), 0600)
	sc := parseS(t, agentYAML)
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: "approved-public", Single: &onboarding.Single{Build: sc.App.Build, Health: sc.App.Health}, Incident: scenario.Incident{ID: "config-propagation-invalid", Version: "1", Target: "app", Key: "APP_MODE", Value: "broken", ExpectedCheck: "up"}, Agent: sc.Agent, Checks: append(sc.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: sc.Limits}
	digest, e := modelProfileSHA(p)
	if e != nil {
		t.Fatal(e)
	}
	a := modelApproval{ID: "flaskr-first", ProjectID: "flaskr", ProfileSHA256: digest, ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339), EnvFile: filepath.Join(t.TempDir(), "missing.env"), Model: "qwen/qwen3-coder-30b-a3b-instruct", Provider: "siliconflow/fp8", MaxCalls: 10, MaxTokens: 2048, InPricePerM: .07, OutPricePerM: .28, MaxRunUSD: .05}
	history := t.TempDir()
	// Pre-claim model/tool compat preflight reads the provider catalog; stub
	// it locally so the test never touches the network.
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"qwen/qwen3-coder-30b-a3b-instruct","supported_parameters":["tools"]}]}`))
	}))
	defer catalog.Close()
	oldCatalog := openRouterModelsURL
	openRouterModelsURL = catalog.URL
	defer func() { openRouterModelsURL = oldCatalog }()
	api := &localapi.Server{Execute: map[string]execution.Execute{}}
	if e = configureOnboarding(api, []serverProject{{ID: "flaskr", Name: "Public", Project: root, ModelApproval: &a}}, history); e != nil {
		t.Fatal(e)
	}
	raw, _ := yaml.Marshal(p)
	input := localapi.OnboardRequest{ProjectID: "flaskr", ProfileYAML: string(raw)}
	reg, fn, e := api.Onboarding.Register(context.Background(), input)
	if e != nil || fn == nil || !reg.Experiment.Available {
		t.Fatal(reg, e)
	}
	if _, e = os.Stat(filepath.Join(history, ".model-attempts")); !os.IsNotExist(e) {
		t.Fatal("registration consumed approval or read credential")
	}
	if p.Agent.LLM != nil {
		t.Fatal("approval mutated caller profile")
	}
	// Credential is intentionally absent: non-billing preflight stops before
	// engine AND before the attempt is claimed, so no allowance is burned and
	// no provider request is attempted.
	if _, e = fn(context.Background(), "run-first", t.TempDir(), func(string, any) error { return nil }); e == nil || !strings.Contains(e.Error(), "cannot open environment file") {
		t.Fatal("missing credential did not stop before engine", e)
	}
	if _, e = os.Stat(filepath.Join(history, ".model-attempts")); !os.IsNotExist(e) {
		t.Fatal("attempt claimed despite failed key preflight")
	}
	api2 := &localapi.Server{Execute: map[string]execution.Execute{}}
	if e = configureOnboarding(api2, []serverProject{{ID: "flaskr", Name: "Public", Project: root, ModelApproval: &a}}, history); e != nil {
		t.Fatal(e)
	}
	fn2 := api2.Execute[reg.Experiment.ID]
	if fn2 == nil {
		t.Fatal("registration did not reopen")
	}
	// The approval was never consumed, so a retry fails the same preflight
	// check rather than "already used"; claim-consumption semantics are
	// covered by TestModelApprovalClaimSingleUseAndRestart.
	if _, e = fn2(context.Background(), "run-second", t.TempDir(), func(string, any) error { return nil }); e == nil || !strings.Contains(e.Error(), "cannot open environment file") {
		t.Fatal("unclaimed approval did not fail at the same preflight check", e)
	}
	p.Agent.LLM = &scenario.AgentLLM{Model: "unapproved"}
	bad, _ := yaml.Marshal(p)
	if _, _, e = api.Onboarding.Register(context.Background(), localapi.OnboardRequest{ProjectID: "flaskr", ProfileYAML: string(bad)}); e == nil {
		t.Fatal("browser model bypass accepted")
	}
}

func TestOperatorApprovalProfileMismatchAndExpiredStart(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "")
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "app"), 0700)
	os.Mkdir(filepath.Join(root, "agent"), 0700)
	os.WriteFile(filepath.Join(root, "app/Dockerfile"), []byte("FROM scratch\n"), 0600)
	os.WriteFile(filepath.Join(root, "agent/Dockerfile"), []byte("FROM scratch\n"), 0600)
	sc := parseS(t, agentYAML)
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: "approved-public", Single: &onboarding.Single{Build: sc.App.Build, Health: sc.App.Health}, Incident: scenario.Incident{ID: "config-propagation-invalid", Version: "1", Target: "app", Key: "APP_MODE", Value: "broken", ExpectedCheck: "up"}, Agent: sc.Agent, Checks: append(sc.Checks, scenario.Check{ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}), Preserve: []string{"unrelated"}, Limits: sc.Limits}
	a, _, _ := approvalFixture(t)
	a.ProfileSHA256, _ = modelProfileSHA(p)
	a.ExpiresAt = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	history := t.TempDir()
	api := &localapi.Server{Execute: map[string]execution.Execute{}}
	if e := configureOnboarding(api, []serverProject{{ID: "flaskr", Project: root, ModelApproval: &a}}, history); e != nil {
		t.Fatal(e)
	}
	p.Name = "different"
	raw, _ := yaml.Marshal(p)
	if _, _, e := api.Onboarding.Register(context.Background(), localapi.OnboardRequest{ProjectID: "flaskr", ProfileYAML: string(raw)}); e == nil {
		t.Fatal("different profile accepted")
	}
	p.Name = "approved-public"
	raw, _ = yaml.Marshal(p)
	_, fn, e := api.Onboarding.Register(context.Background(), localapi.OnboardRequest{ProjectID: "flaskr", ProfileYAML: string(raw)})
	if e != nil {
		t.Fatal(e)
	}
	a.ExpiresAt = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if _, e = fn(context.Background(), "run-expired", t.TempDir(), func(string, any) error { return nil }); e == nil {
		t.Fatal("mutated/expired grant accepted")
	}
	if _, e = os.Stat(filepath.Join(history, ".model-attempts")); !os.IsNotExist(e) {
		t.Fatal("invalid grant consumed or reached credential access")
	}
}

func TestModelApprovalCannotRenewByChangingHistory(t *testing.T) {
	a, _, now := approvalFixture(t)
	if e := claimModelAttempt(t.TempDir(), a, "run-one", now); e != nil {
		t.Fatal(e)
	}
	if e := claimModelAttempt(t.TempDir(), a, "run-two", now); e == nil {
		t.Fatal("history move renewed approval")
	}
}

func TestExplicitAggregateTokenAllowanceSeparateFromReplyCap(t *testing.T) {
	a, p, now := approvalFixture(t)
	a.MaxTotalTokens = 9000
	if e := a.validate(now); e != nil {
		t.Fatal(e)
	}
	a.apply(&p)
	if p.Agent.LLM.MaxTotalTokens != 9000 || p.Agent.LLM.MaxTokens != a.MaxTokens {
		t.Fatal("aggregate and reply caps conflated")
	}
	a.MaxTotalTokens = -1
	if a.validate(now) == nil {
		t.Fatal("negative aggregate tokens accepted")
	}
}

func TestModelApprovalKeyExposureSeparateFromSingleRunBudget(t *testing.T) {
	a, p, now := approvalFixture(t)
	a.MaxKeyRemainingUSD = .50
	if err := a.match(a.ProjectID, p, now); err != nil {
		t.Fatal(err)
	}
	a.apply(&p)
	if p.Agent.LLM.MaxCostUSD != .05 || p.Agent.LLM.MaxCalls != 10 {
		t.Fatal("credential ceiling raised run allowance")
	}
	a.MaxRunUSD = .50
	if a.validate(now) == nil {
		t.Fatal("larger run approval bypassed bounded contract")
	}
	a.MaxRunUSD = .05
	a.MaxKeyRemainingUSD = .01
	if a.validate(now) == nil {
		t.Fatal("credential cap below run accepted")
	}
}

func TestKeyExposurePolicyRejectsNonfiniteAndOversizedValues(t *testing.T) {
	for _, ceiling := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -.1, 5.01} {
		a, _, now := approvalFixture(t)
		a.MaxKeyRemainingUSD = ceiling
		if a.validate(now) == nil {
			t.Fatal("invalid credential exposure accepted", ceiling)
		}
	}
}

func TestExplicitOperatorScopeIsSeparateBoundToOwnerProfileAndDoesNotGrantExecution(t *testing.T) {
	a, p, now := approvalFixture(t)
	a.Scope = "operator-run"
	a.Owner = a.ProjectID
	a.MaxCalls = 1000
	a.MaxTokens = 32000
	a.MaxTotalTokens = 5000000
	a.MaxRunUSD = 25
	a.MaxKeyRemainingUSD = 25
	a.ModelContextTokens = 200000
	a.ModelMaxOutputTokens = 64000
	a.MaxSteps = p.Agent.MaxSteps
	a.MaxSeconds = int(p.Limits.Agent.Duration / time.Second)
	if a.MaxSteps < 1 {
		p.Agent.MaxSteps = 1000
		a.MaxSteps = 1000
	}
	if a.MaxSeconds < 1 {
		p.Limits.Agent.Duration = 1800 * time.Second
		a.MaxSeconds = 1800
	}
	digest, e := modelProfileSHA(p)
	if e != nil {
		t.Fatal(e)
	}
	a.ProfileSHA256 = digest
	if e := a.match(a.ProjectID, p, now); e != nil {
		t.Fatal(e)
	}
	a.Owner = "another-owner"
	if a.match(a.ProjectID, p, now) == nil {
		t.Fatal("cross-owner match")
	}
	a.Owner = a.ProjectID
	a.Scope = "developer-test"
	if a.validate(now) == nil {
		t.Fatal("operator limits inherited by test grant")
	}
	a.Scope = "operator-run"
	a.apply(&p)
	if p.Agent.LLM.RunScope != "operator-run" || p.Agent.LLM.MaxCalls != 1000 || p.Agent.LLM.MaxCostUSD != 25 {
		t.Fatal("operator policy lost")
	}
}
