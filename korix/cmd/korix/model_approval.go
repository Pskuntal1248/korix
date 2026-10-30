package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/runpolicy"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
)

// modelApproval is an operator-owned, single-profile, single-attempt allowance.
// It is not user consent by itself. No raw credential is stored here or in the
// browser profile. The fixed key file is read only by an authorized execution.
// This slice deliberately does not enable general API caller-selected models.
type modelApproval struct {
	NativeMessages *scenario.NativeMessages `json:"native_messages,omitempty"`
	NativeEnvelope string                   `json:"native_envelope,omitempty"`
	// Only explicit operator-run changes product bounds. Empty scope remains the
	// existing developer first-run contract, never an implicit new allowance.
	Scope                string `json:"scope,omitempty"`
	Owner                string `json:"owner,omitempty"`
	ModelContextTokens   int    `json:"model_context_tokens,omitempty"`
	ModelMaxOutputTokens int    `json:"model_max_output_tokens,omitempty"`
	MaxSteps             int    `json:"max_steps,omitempty"`
	MaxSeconds           int    `json:"max_seconds,omitempty"`
	ProductProfile       string `json:"product_profile,omitempty"`

	ID             string  `json:"id"`
	ProjectID      string  `json:"project_id"`
	ProfileSHA256  string  `json:"profile_sha256"`
	ExpiresAt      string  `json:"expires_at"`
	EnvFile        string  `json:"env_file"`
	Model          string  `json:"model"`
	Provider       string  `json:"provider"`
	MaxCalls       int     `json:"max_calls"`
	MaxTokens      int     `json:"max_tokens"`
	MaxTotalTokens int     `json:"max_total_tokens,omitempty"`
	InPricePerM    float64 `json:"input_usd_per_million"`
	OutPricePerM   float64 `json:"output_usd_per_million"`
	MaxRunUSD      float64 `json:"max_run_usd"`
	// Operator-approved credential exposure only, never a larger run allowance.
	MaxKeyRemainingUSD float64 `json:"max_key_remaining_usd,omitempty"`
}

var approvalID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
var approvalModelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,127}$`)

func modelProfileSHA(p onboarding.Profile) (string, error) {
	if p.Agent == nil || p.Agent.LLM != nil {
		return "", errors.New("browser model configuration forbidden")
	}
	b, e := yaml.Marshal(p)
	if e != nil {
		return "", errors.New("profile unavailable")
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func (a modelApproval) validate(now time.Time) error {
	expiry, e := time.Parse(time.RFC3339, a.ExpiresAt)
	finitePositive := func(n float64) bool { return n > 0 && !math.IsNaN(n) && !math.IsInf(n, 0) }
	if !approvalID.MatchString(a.ID) || !approvalID.MatchString(a.ProjectID) || !snapshotDigest(a.ProfileSHA256) || e != nil || !expiry.After(now) || expiry.After(now.Add(24*time.Hour)) {
		return errors.New("invalid or expired model approval identity")
	}
	operatorRun := a.Scope == string(runpolicy.OperatorRun)
	if a.Scope != "" && a.Scope != string(runpolicy.DeveloperTest) && !operatorRun {
		return errors.New("explicit known model approval scope required")
	}
	if operatorRun {
		if e := (runpolicy.Policy{Scope: runpolicy.OperatorRun, Identity: a.ID, Owner: a.Owner, Allowance: experiment.Budget{MaxUSD: a.MaxRunUSD, MaxCalls: a.MaxCalls, MaxTokens: a.MaxTotalTokens, MaxSteps: a.MaxSteps, MaxSeconds: a.MaxSeconds}, ModelContextTokens: a.ModelContextTokens, ModelMaxOutputTokens: a.ModelMaxOutputTokens, ReplyTokens: a.MaxTokens}).Validate(); e != nil {
			return e
		}
		if a.MaxKeyRemainingUSD != 0 && (!finitePositive(a.MaxKeyRemainingUSD) || a.MaxKeyRemainingUSD < a.MaxRunUSD) {
			return errors.New("explicit finite credential exposure must cover operator run")
		}
		if a.MaxTotalTokens > 10000000 || a.MaxSeconds > 1800 || !filepath.IsAbs(a.EnvFile) || !approvalModelID.MatchString(a.Model) || !approvalModelID.MatchString(a.Provider) || !finitePositive(a.InPricePerM) || !finitePositive(a.OutPricePerM) {
			return errors.New("fixed operator model/route/prices and private key path required")
		}
		return nil
	}
	if a.MaxKeyRemainingUSD != 0 && (!finitePositive(a.MaxKeyRemainingUSD) || a.MaxKeyRemainingUSD < a.MaxRunUSD || a.MaxKeyRemainingUSD > 5) {
		return errors.New("explicit credential exposure ceiling must cover run and be no greater than5USD")
	}
	if a.MaxTotalTokens < 0 || a.MaxTotalTokens > 10000000 {
		return errors.New("invalid aggregate input+output token allowance")
	}
	if !filepath.IsAbs(a.EnvFile) || !approvalModelID.MatchString(a.Model) || !approvalModelID.MatchString(a.Provider) || a.MaxCalls < 1 || a.MaxCalls > 10 || a.MaxTokens < 1 || a.MaxTokens > 4096 || !finitePositive(a.InPricePerM) || !finitePositive(a.OutPricePerM) || !finitePositive(a.MaxRunUSD) || a.MaxRunUSD > 0.05 {
		return errors.New("model approval exceeds bounded first-run contract")
	}
	return nil
}
func (a modelApproval) match(project string, p onboarding.Profile, now time.Time) error {
	if e := a.validate(now); e != nil {
		return e
	}
	digest, e := modelProfileSHA(p)
	if a.Scope == string(runpolicy.OperatorRun) && (a.Owner != project || p.Agent == nil || p.Agent.MaxSteps != a.MaxSteps || int(p.Limits.Agent.Duration/time.Second) != a.MaxSeconds) {
		return errors.New("operator owner or exact step/deadline policy does not match project/profile")
	}
	if e != nil || a.ProjectID != project || digest != a.ProfileSHA256 {
		return errors.New("model approval does not match project/profile")
	}
	return nil
}
func (a modelApproval) apply(p *onboarding.Profile) {
	agent := *p.Agent
	p.Agent = &agent
	p.Agent.Tools = append(append([]string(nil), p.Agent.Tools...), "llm")
	p.Agent.LLM = &scenario.AgentLLM{NativeMessages: a.NativeMessages, NativeEnvelope: a.NativeEnvelope, RunScope: a.Scope, ModelContextTokens: a.ModelContextTokens, ModelMaxOutputTokens: a.ModelMaxOutputTokens, ProductProfile: a.ProductProfile, Endpoint: "https://openrouter.ai/api/v1/chat/completions", Model: a.Model, Provider: a.Provider, KeyEnv: "OPENROUTER_API_KEY", MaxCalls: a.MaxCalls, MaxTokens: a.MaxTokens, MaxTotalTokens: a.MaxTotalTokens, InPricePerM: a.InPricePerM, OutPricePerM: a.OutPricePerM, MaxCostUSD: a.MaxRunUSD}
}

// claimModelAttempt consumes before any inference or engine effects. A failed,
// cancelled, interrupted or uncertain attempt never silently restores approval.
// The server's exclusive history-root lock owns the surrounding directory.
func claimModelAttempt(history string, a modelApproval, runID string, now time.Time) error {
	if e := a.validate(now); e != nil {
		return e
	}
	if !approvalID.MatchString(runID) {
		return errors.New("invalid run identity")
	}
	root := filepath.Join(history, ".model-attempts")
	if e := os.MkdirAll(root, 0700); e != nil {
		return errors.New("model allowance storage unavailable")
	}
	st, e := os.Lstat(root)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("unsafe model allowance storage")
	}
	if e = os.Chmod(root, 0700); e != nil {
		return errors.New("model allowance storage permissions unavailable")
	}
	// The history-local claim below is kept for existing installations and
	// inspection. A second stable claim prevents a moved history directory from
	// granting another single attempt for the same approval identity.
	stateRoot, e := os.UserConfigDir()
	if e != nil {
		return errors.New("stable model allowance storage unavailable")
	}
	stableRoot := filepath.Join(stateRoot, "korix", "model-claims")
	if e = os.MkdirAll(stableRoot, 0700); e != nil {
		return errors.New("stable model allowance storage unavailable")
	}
	stableInfo, e := os.Lstat(stableRoot)
	if e != nil || !stableInfo.IsDir() || stableInfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("unsafe stable model allowance storage")
	}
	if _, e = os.Lstat(filepath.Join(root, a.ID+".json")); !os.IsNotExist(e) {
		return errors.New("model approval already used or unavailable")
	}
	stable, e := os.OpenFile(filepath.Join(stableRoot, a.ID+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return errors.New("model approval already used or unavailable across histories")
	}
	stableBody, _ := json.Marshal(struct{ ApprovalID, RunID, ClaimedAt string }{a.ID, runID, now.UTC().Format(time.RFC3339Nano)})
	_, we := stable.Write(stableBody)
	se := stable.Sync()
	ce := stable.Close()
	if errors.Join(we, se, ce) != nil {
		return errors.New("stable model approval claim uncertain; not reusable")
	}
	sd, e := os.Open(stableRoot)
	if e != nil {
		return errors.New("stable model claim directory sync unavailable")
	}
	e = errors.Join(sd.Sync(), sd.Close())
	if e != nil {
		return e
	}
	// Bind the claim to the stable approval ID, not a mutable model/profile hash.
	// Reusing an ID with changed config must not reset the spending allowance.
	path := filepath.Join(root, a.ID+".json")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return errors.New("model approval already used or unavailable")
	}
	body, _ := json.Marshal(struct{ ApprovalID, RunID, ClaimedAt string }{a.ID, runID, now.UTC().Format(time.RFC3339Nano)})
	_, writeErr := f.Write(body)
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return errors.New("model approval claim uncertain; not reusable")
	}
	d, e := os.Open(root)
	if e != nil {
		return errors.New("model approval directory sync unavailable")
	}
	e = d.Sync()
	d.Close()
	if e != nil {
		return fmt.Errorf("model approval directory sync unavailable")
	}
	return nil
}
