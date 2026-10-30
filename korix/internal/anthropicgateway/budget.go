// Package anthropicgateway provides a fail-closed financial boundary for a
// raw Anthropic Messages passthrough. Transport and provider receipt lookup
// remain explicit ports; configured llmbroker selects them for operator runs.
// This package alone creates no provider key or network dial.
package anthropicgateway

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/experiment"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"math"
	"regexp"
	"sync"
)

type Request struct {
	// Body is forwarded exactly. No model-owned route or credential is accepted.
	Body        []byte
	WorstUSD    float64
	WorstTokens int
}
type Response struct {
	Body         []byte
	GenerationID string
}
type Receipt struct {
	GenerationID string
	USD          float64
	Tokens       int
	Model        string
	Provider     string
}
type reservationKey struct{}

type Forward func(context.Context, []byte) (Response, error)
type Reconcile func(context.Context, string) (Receipt, error)

type Boundary struct {
	mu                       sync.Mutex
	ledger                   *experiment.Ledger
	attempt, model, provider string
	forward                  Forward
	reconcile                Reconcile
	stopped                  bool
	seen                     map[string]bool
}

func New(ledger *experiment.Ledger, attempt, model, provider string, forward Forward, reconcile Reconcile) (*Boundary, error) {
	if ledger == nil || !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`).MatchString(attempt) || !regexp.MustCompile(`^anthropic/claude-[a-z0-9][a-z0-9.-]{0,100}$`).MatchString(model) || provider != "Anthropic" || forward == nil || reconcile == nil {
		return nil, errors.New("fixed actual Claude model/provider and shared budget ports required")
	}
	return &Boundary{ledger: ledger, attempt: attempt, model: model, provider: provider, forward: forward, reconcile: reconcile, seen: map[string]bool{}}, nil
}

func (b *Boundary) Complete(ctx context.Context, r Request) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return nil, errors.New("Anthropic passthrough stopped; no retry")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if len(r.Body) == 0 || len(r.Body) > 262144 || r.WorstUSD <= 0 || math.IsNaN(r.WorstUSD) || math.IsInf(r.WorstUSD, 0) || r.WorstTokens < 1 {
		return nil, errors.New("bounded verified request reservation required")
	}
	parsed, parseErr := jsonoracle.Decode(string(r.Body))
	object, ok := parsed.(map[string]any)
	if parseErr != nil || !ok || object["model"] != b.model {
		return nil, errors.New("raw request must name the exact operator-fixed Claude model")
	}
	id, e := b.ledger.Reserve(b.attempt, r.WorstUSD, r.WorstTokens)
	if e != nil {
		return nil, e
	}
	unknown := func() ([]byte, error) {
		b.stopped = true
		_ = b.ledger.SettleUnknown(id)
		return nil, errors.New("provider outcome or billing unconfirmed; aggregate experiment stopped")
	}
	// Take a copy so the network port cannot mutate the caller's validated body.
	ctx = context.WithValue(ctx, reservationKey{}, r.WorstTokens)
	response, e := b.forward(ctx, append([]byte(nil), r.Body...))
	if e != nil || ctx.Err() != nil || len(response.Body) == 0 || len(response.Body) > 4<<20 || !regexp.MustCompile(`^gen-[0-9A-Za-z-]{1,124}$`).MatchString(response.GenerationID) {
		return unknown()
	}
	if b.seen[response.GenerationID] {
		return unknown()
	}
	b.seen[response.GenerationID] = true
	receipt, e := b.reconcile(ctx, response.GenerationID)
	if e != nil || ctx.Err() != nil || receipt.GenerationID != response.GenerationID || receipt.Model != b.model || receipt.Provider != b.provider || receipt.USD < 0 || math.IsNaN(receipt.USD) || math.IsInf(receipt.USD, 0) || receipt.Tokens < 0 {
		return unknown()
	}
	if e = b.ledger.Settle(id, receipt.USD, receipt.Tokens); e != nil {
		b.stopped = true
		return nil, e
	}
	// Withhold client-visible output until confirmed provider settlement. A
	// future SSE server may buffer events, not release unaccounted tool calls.
	return append([]byte(nil), response.Body...), nil
}
