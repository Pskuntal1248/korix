// Package llmbroker is the host-side model client behind the gateway's llm
// tool. It speaks the widely implemented "chat completions" JSON shape, so it
// is provider-neutral: the operator names the endpoint, model and the
// environment variable holding the key. The agent controls none of those.
//
// Status: unit-tested against a local fake server only. It has never called a
// real provider.
package llmbroker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Pskuntal1248/korix/internal/anthropicgateway"
	"github.com/Pskuntal1248/korix/internal/experiment"
)

// Config is fixed by the operator before the run.
type Config struct {
	NativeMessagesPolicy     *anthropicgateway.PricePolicy
	NativeMessagesHTTPPolicy *anthropicgateway.HTTPPolicy
	nativeMessages           *anthropicgateway.Boundary
	ExtendedNative           bool // explicit full-client envelope; all financial caps unchanged

	// ResolvedKey is a preflighted in-memory credential, never serialized or logged.
	ResolvedKey     string `json:"-"`
	Endpoint        string // full https URL of the chat-completions route
	Model           string
	KeyFile         string   // optional literal env file; process environment takes precedence
	ToolNames       []string // fixed native tool allowlist
	ReasoningEffort string   // empty keeps provider default; none disables thinking
	KeyEnv          string   // NAME of the env var in the Korix process holding the key
	MaxTokens       int      // cap on the reply, sent to the provider
	MaxReply        int      // bytes read back and returned (default 16 KiB)
	Timeout         time.Duration
	// Cost guard. All three are required: with no price or cap Korix cannot
	// bound spending, so New refuses (fail closed). Prices are USD per million
	// tokens, copied by the operator from the provider's page for THIS model
	// and provider. Korix cannot check them.
	InPerM, OutPerM float64
	MaxRunUSD       float64
	// Provider, if set, pins routing to that one provider slug with no
	// fallbacks. Every request also carries data_collection "deny" and the
	// prices above as max_price (OpenRouter's provider object); a provider that
	// does not honour them is outside what Korix can enforce.
	Provider string
	// AllowLoopbackHTTP lets tests use a local http server. Never set by the CLI.
	AllowLoopbackHTTP bool
}

type Broker struct {
	nativeReservedTokens int64
	nativeTransport      http.RoundTripper
	cfg                  Config
	key                  string
	client               *http.Client

	mu                 sync.Mutex // one call at a time, so there is never more than one in flight
	spent              float64    // USD the provider reported, summed
	calls              int
	inputTokens        int64
	outputTokens       int64
	tokenMeasuredCalls int
	broken             bool // set when a cost could not be read: no further calls
	halted             bool // confirmed usage exceeded bounds; evidence remains known

	// Optional experiment-level aggregate budget (internal/experiment). When
	// set, every billable call reserves its worst case against the ledger
	// BEFORE the request is issued and settles with provider-confirmed usage
	// after; an unknown billing outcome stops the whole experiment, not just
	// this broker. The per-run MaxRunUSD cap above stays as the inner bound.
	expLedger  *experiment.Ledger
	expAttempt string
}

// SetExperimentLedger attaches an experiment-level aggregate budget. Every
// billable call then reserves its worst case (same bound as the per-run
// pre-check) under the given attempt identity before any provider effect.
// A nil ledger detaches and restores per-run-only accounting. The attempt
// identity is validated by the ledger on the first reserve.
func (b *Broker) SetExperimentLedger(l *experiment.Ledger, attempt string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.expLedger == l && b.expAttempt == attempt {
		return
	}
	b.cfg.nativeMessages = nil
	b.expLedger = l
	b.expAttempt = attempt
}

type Usage struct {
	NativeReservedTokens int64   `json:"native_reserved_tokens,omitempty"`
	Calls                int     `json:"calls"`
	ReportedUSD          float64 `json:"provider_reported_usd"`
	CostComplete         bool    `json:"cost_complete"`
	InputTokens          *int64  `json:"input_tokens"`
	OutputTokens         *int64  `json:"output_tokens"`
	TotalTokens          *int64  `json:"total_tokens"`
	TokenMeasuredCalls   int     `json:"token_measured_calls"`
	TokensComplete       bool    `json:"tokens_complete"`
}

func (b *Broker) Usage() Usage {
	b.mu.Lock()
	defer b.mu.Unlock()
	usage := Usage{NativeReservedTokens: b.nativeReservedTokens, Calls: b.calls, ReportedUSD: b.spent, CostComplete: !b.broken, TokenMeasuredCalls: b.tokenMeasuredCalls, TokensComplete: b.tokenMeasuredCalls == b.calls}
	if b.tokenMeasuredCalls > 0 {
		input, output, total := b.inputTokens, b.outputTokens, b.inputTokens+b.outputTokens
		usage.InputTokens = &input
		usage.OutputTokens = &output
		usage.TotalTokens = &total
	}
	return usage
}

// Spent reports the provider-reported total so far.
func (b *Broker) Spent() float64 { b.mu.Lock(); defer b.mu.Unlock(); return b.spent }

// worstCase is a conservative upper bound for the next call: it treats every
// prompt byte (plus wrapper slack) as an input token, which a tokenizer does
// not exceed for ordinary text, and assumes the full MaxTokens is produced.
// It cannot cover reasoning tokens a model may bill beyond max_tokens; the
// reconcile step below stops the run if actual cost overshoots.
func (b *Broker) worstCase(prompt string) float64 {
	in := float64(len(prompt) + 256)
	return (in*b.cfg.InPerM + float64(b.cfg.MaxTokens)*b.cfg.OutPerM) / 1e6
}

// New validates the config and reads the key once. The key is never logged or
// included in an error.
func New(c Config) (*Broker, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, errors.New("llmbroker: endpoint must be a plain URL without credentials")
	}
	if u.Scheme != "https" {
		if !(c.AllowLoopbackHTTP && u.Scheme == "http" && isLoopback(u.Hostname())) {
			return nil, errors.New("llmbroker: endpoint must be https")
		}
	}
	if strings.TrimSpace(c.Model) == "" || c.KeyEnv == "" {
		return nil, errors.New("llmbroker: model and key env name are required")
	}
	if c.ReasoningEffort != "" && c.ReasoningEffort != "none" {
		return nil, errors.New("llmbroker: reasoning effort must be empty or none")
	}
	key := c.ResolvedKey
	if key == "" {
		key = os.Getenv(c.KeyEnv)
	}
	if key == "" && c.KeyFile != "" {
		var err error
		key, err = ReadKeyFile(c.KeyFile, c.KeyEnv)
		if err != nil {
			return nil, err
		}
	}
	if key == "" {
		return nil, fmt.Errorf("llmbroker: environment variable %s is empty", c.KeyEnv)
	}
	if !(c.InPerM > 0 && c.OutPerM > 0 && c.MaxRunUSD > 0) || math.IsInf(c.InPerM, 0) || math.IsInf(c.OutPerM, 0) || math.IsInf(c.MaxRunUSD, 0) {
		return nil, errors.New("llmbroker: input price, output price and a per-run dollar cap are all required (cost cannot be bounded otherwise)")
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = 512
	}
	if c.MaxReply <= 0 {
		c.MaxReply = 16 << 10
	}
	if c.Timeout <= 0 {
		c.Timeout = 30 * time.Second
	}
	cl := &http.Client{
		Timeout: c.Timeout,
		// A redirect could carry the key to another host: refuse all of them.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Broker{cfg: c, key: key, client: cl}, nil
}

func isLoopback(h string) bool {
	ip := net.ParseIP(h)
	return h == "localhost" || (ip != nil && ip.IsLoopback())
}

type chatReq struct {
	Model         string     `json:"model"`
	Messages      []message  `json:"messages"`
	MaxTokens     int        `json:"max_tokens"`
	Stream        bool       `json:"stream"`
	Provider      *provider  `json:"provider,omitempty"`
	Reasoning     *reasoning `json:"reasoning,omitempty"`
	Tools         []Tool     `json:"tools,omitempty"`
	ToolChoice    string     `json:"tool_choice,omitempty"`
	ParallelTools *bool      `json:"parallel_tool_calls,omitempty"`
}

// provider is OpenRouter's routing object. data_collection "deny" is always
// sent (no opt-out here). max_price makes the provider enforce the operator's
// per-million-token prices as a ceiling. order and allow_fallbacks are sent
// only when the operator pins a provider slug.
type reasoning struct {
	Effort string `json:"effort"`
}

type provider struct {
	Order             []string  `json:"order,omitempty"`
	AllowFallbacks    *bool     `json:"allow_fallbacks,omitempty"`
	DataCollection    string    `json:"data_collection"`
	RequireParameters bool      `json:"require_parameters,omitempty"`
	MaxPrice          *maxPrice `json:"max_price,omitempty"`
}
type maxPrice struct {
	Prompt     string `json:"prompt"`
	Completion string `json:"completion"`
	Request    string `json:"request"` // "0": refuse endpoints that add a per-request fee
}

type message = Message
type chatResp struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		Cost             *float64 `json:"cost"`
		PromptTokens     *int     `json:"prompt_tokens"`
		CompletionTokens *int     `json:"completion_tokens"`
	} `json:"usage"`
}

var ErrCostCap = errors.New("llmbroker: next call could exceed the per-run dollar cap")

// Complete sends one user message and returns the first reply, bounded.
func (b *Broker) Complete(ctx context.Context, prompt string) (string, error) {
	out, err := b.complete(ctx, []Message{{Role: "user", Content: prompt}}, false)
	return out.Content, err
}
func (b *Broker) complete(ctx context.Context, messages []Message, native bool) (Message, error) {
	return b.completeWithPreflight(ctx, messages, native, false)
}
func (b *Broker) completeWithPreflight(ctx context.Context, messages []Message, native bool, preflight bool) (Message, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.broken {
		return Message{}, errors.New("llmbroker: stopped because a call's cost could not be read")
	}
	if b.halted {
		return Message{}, errors.New("llmbroker: stopped after confirmed usage exceeded the allowance")
	}

	cr0 := chatReq{Model: b.cfg.Model, Messages: messages, MaxTokens: b.cfg.MaxTokens}
	if b.cfg.ReasoningEffort != "" {
		cr0.Reasoning = &reasoning{Effort: b.cfg.ReasoningEffort}
	}
	cr0.Provider = &provider{
		DataCollection: "deny",
		MaxPrice: &maxPrice{
			Prompt:     strconv.FormatFloat(b.cfg.InPerM, 'f', -1, 64),
			Completion: strconv.FormatFloat(b.cfg.OutPerM, 'f', -1, 64),
			Request:    "0",
		},
	}
	if b.cfg.ReasoningEffort != "" {
		cr0.Provider.RequireParameters = true
	}
	if b.cfg.Provider != "" {
		no := false
		cr0.Provider.Order, cr0.Provider.AllowFallbacks = []string{b.cfg.Provider}, &no
	}
	if native {
		cr0.Tools = b.nativeTools()
		if preflight {
			cr0.Tools = []Tool{{Type: "function", Function: ToolFunction{Name: "preflight_echo", Description: "Echo only the fixed capability probe value; never an application effect", Parameters: map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string", "enum": []string{"ok"}}}, "required": []string{"value"}, "additionalProperties": false}}}}
		}
		cr0.ToolChoice = "auto"
		no := false
		cr0.ParallelTools = &no
		cr0.Provider.RequireParameters = true
	}
	body, marshalErr := json.Marshal(cr0)
	if marshalErr != nil {
		return Message{}, errors.New("llmbroker: request encoding failed")
	}
	// Exact serialized cap includes tool schemas, routing and JSON escaping.
	// It is independent of model context/price affordability. Never truncate.
	if native && len(body) > 256<<10 {
		return Message{}, errors.New("llmbroker: serialized native request exceeds256KiB")
	}
	// Reserve serialized history, tools and wrapper bytes, not just the last prompt.
	if b.spent+(float64(len(body)+256)*b.cfg.InPerM+float64(b.cfg.MaxTokens)*b.cfg.OutPerM)/1e6 > b.cfg.MaxRunUSD {
		return Message{}, ErrCostCap
	}
	// Request construction is pure local validation: it must complete before
	// any reservation so a bad endpoint can never strand one.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, errors.New("llmbroker: bad request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+b.key)
	resID := 0
	resTokens := 0
	if b.expLedger != nil {
		worst := (float64(len(body)+256)*b.cfg.InPerM + float64(b.cfg.MaxTokens)*b.cfg.OutPerM) / 1e6
		// Byte count bounds token count for ordinary text (tokens span
		// multiple bytes), so serialized input plus the full reply cap is a
		// conservative token reserve.
		resTokens = len(body) + 256 + b.cfg.MaxTokens
		id, err := b.expLedger.Reserve(b.expAttempt, worst, resTokens)
		if err != nil {
			return Message{}, err // closed or exhausted: fail closed, no provider effect
		}
		resID = id
	}
	b.calls++
	resp, err := b.client.Do(req)
	if err != nil {
		b.broken = true // request may have reached provider; stop on unknown cost
		if resID != 0 {
			_ = b.expLedger.SettleUnknown(resID)
		}
		return Message{}, errors.New("llmbroker: request failed (details withheld)")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(b.cfg.MaxReply)*4+4096))
	if err != nil {
		b.broken = true
		if resID != 0 {
			_ = b.expLedger.SettleUnknown(resID)
		}
		return Message{}, errors.New("llmbroker: reading reply failed")
	}
	if resp.StatusCode != http.StatusOK {
		b.broken = true // HTTP failure does not establish zero billed usage
		if resID != 0 {
			_ = b.expLedger.SettleUnknown(resID)
		}
		// No retry: a 429 or error stops this call. The body is not echoed.
		return Message{}, fmt.Errorf("llmbroker: provider returned status %d (class=%s; billing=unknown)", resp.StatusCode, safeProviderFailure(raw))
	}
	var cr chatResp
	if strictJSON(string(raw)) != nil || json.Unmarshal(raw, &cr) != nil || len(cr.Choices) != 1 {
		b.broken = true
		if resID != 0 {
			_ = b.expLedger.SettleUnknown(resID)
		}
		return Message{}, errors.New("llmbroker: unexpected reply shape")
	}
	if cr.Usage == nil || cr.Usage.Cost == nil ||
		*cr.Usage.Cost < 0 || math.IsNaN(*cr.Usage.Cost) || math.IsInf(*cr.Usage.Cost, 0) {
		b.broken = true // fail closed: we cannot account for this or later calls
		if resID != 0 {
			_ = b.expLedger.SettleUnknown(resID)
		}
		return Message{}, errors.New("llmbroker: reply carried no usable cost; stopping further calls")
	}
	// Token counts are optional, but when present they must be sane: a
	// negative or overflowing count makes the billing outcome unreadable,
	// which stops the experiment like any other unknown usage.
	confirmedTokens := resTokens
	if cr.Usage.PromptTokens != nil || cr.Usage.CompletionTokens != nil {
		if cr.Usage.PromptTokens == nil || cr.Usage.CompletionTokens == nil ||
			*cr.Usage.PromptTokens < 0 || *cr.Usage.CompletionTokens < 0 ||
			*cr.Usage.PromptTokens > math.MaxInt32 || *cr.Usage.CompletionTokens > math.MaxInt32 ||
			int64(*cr.Usage.PromptTokens)+int64(*cr.Usage.CompletionTokens) > math.MaxInt32 {
			b.broken = true
			if resID != 0 {
				_ = b.expLedger.SettleUnknown(resID)
			}
			return Message{}, errors.New("llmbroker: reply carried unusable token usage; stopping further calls")
		}
		confirmedTokens = *cr.Usage.PromptTokens + *cr.Usage.CompletionTokens
		b.inputTokens += int64(*cr.Usage.PromptTokens)
		b.outputTokens += int64(*cr.Usage.CompletionTokens)
		b.tokenMeasuredCalls++
	}
	b.spent += *cr.Usage.Cost
	if resID != 0 {
		// Confirmed tokens release the unused part of the token reserve; when
		// the provider omits token counts the full reserve stands (cost is
		// still settled, so this is not an unknown-billing stop).
		if err := b.expLedger.Settle(resID, *cr.Usage.Cost, confirmedTokens); err != nil {
			// Accounting inconsistency: the reservation's outcome is no
			// longer provable, so stop the broker AND close the ledger.
			b.broken = true
			_ = b.expLedger.SettleUnknown(resID)
			return Message{}, errors.New("llmbroker: experiment budget settle failed; stopping further calls")
		}
	}
	// A confirmed overage remains recorded, but its reply cannot authorize
	// another action or model call, even without an experiment ledger attached.
	if b.spent > b.cfg.MaxRunUSD {
		b.halted = true
		return Message{}, errors.New("llmbroker: confirmed cost exceeded per-run allowance; stopping")
	}
	out := cr.Choices[0].Message
	if native {
		validate := b.validateReply
		if preflight {
			validate = validatePreflightReply
		}
		if err := validate(out, cr.Choices[0].FinishReason); err != nil {
			return Message{}, err
		}
	} else if len(out.Content) > b.cfg.MaxReply {
		out.Content = out.Content[:b.cfg.MaxReply]
	}
	return out, nil
}
