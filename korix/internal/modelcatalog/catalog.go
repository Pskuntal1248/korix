// Package modelcatalog exposes provider metadata, never credentials or model
// inference. Advertised API capabilities are not repair reliability evidence.
package modelcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const OpenRouterURL = "https://openrouter.ai/api/v1/models"

type Provider struct {
	ID                       string `json:"id"`
	Name                     string `json:"name"`
	CatalogAvailable         bool   `json:"catalog_available"`
	CredentialInputAvailable bool   `json:"credential_input_available"`
	InferenceAvailable       bool   `json:"inference_available"`
	State                    string `json:"state"`
	Source                   string `json:"source_url"`
}

func Providers() []Provider {
	return []Provider{{"openrouter", "OpenRouter", true, false, false, "public catalog implemented; credential-reference contract only; paid execution gated", "https://openrouter.ai/docs/guides/overview/models"}, {"anthropic", "Anthropic", false, false, false, "adapter pending; native Messages API required, not OpenAI wire format", "https://platform.claude.com/docs/en/api/models/list"}, {"openai", "OpenAI", false, false, false, "adapter pending; account catalog does not prove tool/pricing compatibility", "https://platform.openai.com/docs/api-reference/models/list"}}
}

type Price struct {
	InputUSDPerMillion  string `json:"input_usd_per_million,omitempty"`
	OutputUSDPerMillion string `json:"output_usd_per_million,omitempty"`
	Known               bool   `json:"known"`
	Conditional         bool   `json:"conditional"`
	Basis               string `json:"basis"`
}
type Model struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Provider             string `json:"provider"`
	Context              int64  `json:"context_tokens"`
	MaxOutput            int64  `json:"max_output_tokens"`
	ToolsAdvertised      bool   `json:"tools_advertised"`
	ToolChoiceAdvertised bool   `json:"tool_choice_advertised"`
	MaxTokensAdvertised  bool   `json:"max_tokens_advertised"`
	Candidate            bool   `json:"candidate_for_native_harness"`
	Selectable           bool   `json:"selectable_for_run"`
	Reason               string `json:"reason"`
	Price                Price  `json:"price"`
	Reliability          string `json:"repair_reliability"`
}
type Snapshot struct {
	Provider  string    `json:"provider"`
	FetchedAt time.Time `json:"fetched_at"`
	ExpiresAt time.Time `json:"expires_at"`
	SourceURL string    `json:"source_url"`
	Models    []Model   `json:"models"`
	Total     int       `json:"total"`
	Caveats   []string  `json:"caveats"`
}
type wireModel struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Context      int64    `json:"context_length"`
	Parameters   []string `json:"supported_parameters"`
	Expiration   *string  `json:"expiration_date"`
	Architecture struct {
		Input  []string `json:"input_modalities"`
		Output []string `json:"output_modalities"`
	} `json:"architecture"`
	Top struct {
		Max int64 `json:"max_completion_tokens"`
	} `json:"top_provider"`
	Pricing   map[string]json.RawMessage `json:"pricing"`
	Reasoning struct {
		Mandatory bool `json:"mandatory"`
	} `json:"reasoning"`
}

var decimal = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,24})?$`)

func price(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil || len(s) > 64 || !decimal.MatchString(s) {
		return "", false
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok || v.Sign() < 0 {
		return "", false
	}
	v.Mul(v, big.NewRat(1000000, 1))
	return v.FloatString(8), true
}
func has(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
func Parse(r io.Reader, now time.Time) (Snapshot, error) {
	s := Snapshot{Provider: "openrouter", FetchedAt: now.UTC(), ExpiresAt: now.UTC().Add(15 * time.Minute), SourceURL: OpenRouterURL, Models: []Model{}, Caveats: []string{"public advertised capabilities, not account access or measured tool reliability", "pricing from top provider, not final routed quote; refresh and pin provider before approval", "model selection never authorizes inference or spending", "only first provider catalog currently implemented"}}
	b, e := io.ReadAll(io.LimitReader(r, 12<<20+1))
	if e != nil || len(b) > 12<<20 {
		return s, errors.New("catalog unreadable or exceeds12MiB")
	}
	var w struct {
		Data  []wireModel `json:"data"`
		Total int         `json:"total_count"`
		Links struct {
			Next *string `json:"next"`
		} `json:"links"`
	}
	if e = json.Unmarshal(b, &w); e != nil {
		return s, errors.New("invalid provider catalog JSON")
	}
	if len(w.Data) == 0 || len(w.Data) > 3000 || w.Links.Next != nil || w.Total > len(w.Data) {
		return s, errors.New("catalog empty, oversized or paginated; no partial success")
	}
	seen := map[string]bool{}
	for _, m := range w.Data {
		if m.ID == "" || len(m.ID) > 256 || strings.ContainsAny(m.ID, "\r\n\x00") || seen[m.ID] {
			return s, errors.New("invalid duplicate catalog model")
		}
		seen[m.ID] = true
		if len(m.Name) > 300 {
			m.Name = m.ID
		}
		in, ik := price(m.Pricing["prompt"])
		out, ok := price(m.Pricing["completion"])
		conditional := len(m.Pricing["overrides"]) > 0 && string(m.Pricing["overrides"]) != "[]" && string(m.Pricing["overrides"]) != "null"
		tools := has(m.Parameters, "tools")
		choice := has(m.Parameters, "tool_choice")
		max := has(m.Parameters, "max_tokens")
		candidate := tools && choice && max && has(m.Architecture.Input, "text") && has(m.Architecture.Output, "text") && ik && ok && !conditional && !m.Reasoning.Mandatory && (m.Expiration == nil || *m.Expiration == "")
		reason := "catalog candidate only; live provider/account/cost approval and harness probe required"
		if !candidate {
			reason = "unsupported or unverified tools/text/max_tokens/pricing/reasoning/expiry combination"
		}
		s.Models = append(s.Models, Model{m.ID, m.Name, "openrouter", m.Context, m.Top.Max, tools, choice, max, candidate, false, reason, Price{in, out, ik && ok, conditional, "advertised top-provider per-token USD converted exactly to per-million; not invoice/route quote"}, "unverified"})
	}
	sort.Slice(s.Models, func(i, j int) bool { return s.Models[i].ID < s.Models[j].ID })
	s.Total = len(s.Models)
	return s, nil
}

// Adapter is provider-specific discovery. Implementations must not assume the
// inference protocol is shared; this interface grants no credential access.
type Adapter interface {
	Fetch(context.Context) (Snapshot, error)
}
type OpenRouter struct{ Client *http.Client }

func (a OpenRouter) Fetch(ctx context.Context) (Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, OpenRouterURL, nil)
	c := a.Client
	if c == nil {
		c = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, e := c.Do(req)
	if e != nil {
		return Snapshot{}, errors.New("public catalog request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Snapshot{}, errors.New("public catalog unavailable")
	}
	return Parse(resp.Body, time.Now())
}

type Cache struct {
	mu      sync.Mutex
	Adapter Adapter
	value   Snapshot
}

func (c *Cache) Get(ctx context.Context, query string, candidates bool) (Snapshot, error) {
	if len(query) > 200 {
		return Snapshot{}, errors.New("catalog query too long")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Adapter == nil {
		return Snapshot{}, errors.New("catalog adapter unavailable")
	}
	if c.value.ExpiresAt.Before(time.Now()) {
		s, e := c.Adapter.Fetch(ctx)
		if e != nil {
			return Snapshot{}, e
		}
		c.value = s
	}
	s := c.value
	s.Models = []Model{}
	q := strings.ToLower(strings.TrimSpace(query))
	for _, m := range c.value.Models {
		if (!candidates || m.Candidate) && (q == "" || strings.Contains(strings.ToLower(m.Name+" "+m.ID), q)) {
			s.Models = append(s.Models, m)
		}
	}
	return s, nil
}

// CredentialReference is safe in browser/run config. It is NOT a key, path,
// environment-variable override or permission to read a stored credential.
type CredentialReference struct {
	ID       string `json:"credential_id"`
	Provider string `json:"provider"`
	State    string `json:"state"`
}
type ModelSelection struct {
	Provider          string    `json:"provider"`
	ModelID           string    `json:"model_id"`
	CredentialID      string    `json:"credential_id"`
	CatalogFetchedAt  time.Time `json:"catalog_fetched_at"`
	PaidRunApprovalID string    `json:"paid_run_approval_id"`
}

func Contract() any {
	return map[string]any{"provider_choices": Providers(), "credential_reference": CredentialReference{ID: "opaque-credential-id", Provider: "openrouter", State: "not_connected"}, "model_selection": ModelSelection{Provider: "openrouter", ModelID: "catalog-model-id", CredentialID: "opaque-credential-id", PaidRunApprovalID: "separate-explicit-approval"}, "credential_input_available": false, "requirements": []string{"opaque references only; never raw keys/browser storage/logs", "key input/sealed backend storage route not implemented yet", "never infer provider from key prefix", "each provider needs its own discovery/inference/cost semantics", "separate fresh catalog/account/key-limit/privacy/budget checks before any model run"}}
}
