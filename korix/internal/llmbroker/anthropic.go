package llmbroker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/anthropicgateway"
	"net/http"
)

// CompleteAnthropic keeps exact native JSON inside a fixed controller envelope.
// Only explicitly configured native policies enable this route. Same ledger;
// no dynamic model, endpoint, prices or credentials from agent content.
func (b *Broker) CompleteAnthropic(ctx context.Context, raw string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.broken || b.halted {
		return "", errors.New("broker already stopped")
	}
	if b.cfg.NativeMessagesPolicy == nil || b.cfg.NativeMessagesHTTPPolicy == nil || b.expLedger == nil || !b.cfg.ExtendedNative || len(raw) > 128<<10 || strictJSON(raw) != nil {
		return "", errors.New("explicit native route and shared allowance required")
	}
	var envelope struct {
		Body     string `json:"body"`
		RawQuery string `json:"raw_query"`
		Beta     string `json:"beta"`
		Version  string `json:"version"`
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&envelope) != nil {
		return "", errors.New("native envelope required")
	}
	policy := b.cfg.NativeMessagesHTTPPolicy
	if envelope.RawQuery != policy.RawQuery || envelope.Beta != policy.Beta || envelope.Version != policy.Version {
		return "", errors.New("native metadata differs from reviewed route")
	}
	admit, e := b.cfg.NativeMessagesPolicy.Admission()
	if e != nil {
		return "", e
	}
	request, e := admit([]byte(envelope.Body))
	if e != nil {
		return "", e
	}
	if b.spent+request.WorstUSD > b.cfg.MaxRunUSD {
		return "", errors.New("native per-run allowance insufficient")
	}
	if b.cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, b.cfg.Timeout)
		defer cancel()
	}
	if b.cfg.nativeMessages == nil {
		trip := b.nativeTransport
		if trip == nil {
			trip = http.DefaultTransport
		}
		transport, e := anthropicgateway.NewTransport(trip, "https://openrouter.ai/api/v1", b.key, b.cfg.Model, "Anthropic")
		if e != nil {
			return "", e
		}
		if e := transport.SetPricingPins(*b.cfg.NativeMessagesPolicy); e != nil {
			return "", e
		}
		boundary, e := anthropicgateway.New(b.expLedger, b.expAttempt, b.cfg.Model, "Anthropic", transport.Forward, transport.Reconcile)
		if e != nil {
			return "", e
		}
		b.cfg.nativeMessages = boundary
	}
	ctx = anthropicgateway.WithNativeTransportMetadata(ctx, anthropicgateway.TransportMetadata{RawQuery: envelope.RawQuery, Beta: envelope.Beta, Version: envelope.Version})
	before := b.expLedger.Remaining()
	response, e := b.cfg.nativeMessages.Complete(ctx, request)
	after := b.expLedger.Remaining()
	if after.MaxCalls < before.MaxCalls {
		b.calls += before.MaxCalls - after.MaxCalls
	}
	if e != nil {
		b.broken = true
	} else {
		cost := before.MaxUSD - after.MaxUSD
		if cost < 0 {
			b.broken = true
			return "", errors.New("native ledger accounting drift")
		}
		b.spent += cost
		b.nativeReservedTokens += int64(request.WorstTokens)
	}
	if e == nil && len(response) > 128<<10 {
		b.broken = true
		return "", errors.New("native complete output exceeds private protocol bound")
	}
	return string(response), e
}
