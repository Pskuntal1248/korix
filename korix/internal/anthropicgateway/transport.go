package anthropicgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Injected RoundTripper owns one HTTP transaction, never redirect following.
// No default network transport or credentials are created by this package.
type NativeTransport struct {
	pricing         *PricePolicy
	client          http.RoundTripper
	base, key       string
	model, provider string
}

func NewTransport(client http.RoundTripper, base, key, model, provider string) (*NativeTransport, error) {
	u, e := url.Parse(base)
	if e != nil || u.Scheme != "https" || u.Host != "openrouter.ai" || u.Path != "/api/v1" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || client == nil || key == "" || strings.ContainsAny(key, "\r\n") || !strings.HasPrefix(model, "anthropic/claude-") || provider != "Anthropic" {
		return nil, errors.New("fixed reviewed native provider transport required")
	}
	return &NativeTransport{client: client, base: base, key: key, model: model, provider: provider}, nil
}
func (t *NativeTransport) do(request *http.Request) (*http.Response, error) {
	response, e := t.client.RoundTrip(request)
	if e != nil {
		return nil, e
	}
	if response == nil || response.Body == nil {
		return nil, errors.New("missing provider response")
	}
	if response.Request == nil || response.Request.URL == nil || response.Request.URL.String() != request.URL.String() {
		response.Body.Close()
		return nil, errors.New("redirected or unverifiable provider response")
	}
	return response, nil
}
func (t *NativeTransport) Forward(ctx context.Context, body []byte) (Response, error) {
	metadata, ok := NativeTransportMetadata(ctx)
	if !ok {
		return Response{}, errors.New("native metadata policy required")
	}
	endpoint := t.base + "/messages"
	if metadata.RawQuery != "" {
		endpoint += "?" + metadata.RawQuery
	}
	if t.pricing != nil {
		var object map[string]json.RawMessage
		if json.Unmarshal(body, &object) != nil {
			return Response{}, errors.New("native object required")
		}
		if _, exists := object["provider"]; exists {
			return Response{}, errors.New("agent provider routing forbidden")
		}
		route, _ := json.Marshal(map[string]any{"order": []string{"anthropic"}, "allow_fallbacks": false, "require_parameters": true, "data_collection": "deny", "max_price": map[string]string{"prompt": strconv.FormatFloat(t.pricing.InputUSDPerMillion, 'f', -1, 64), "completion": strconv.FormatFloat(t.pricing.OutputUSDPerMillion, 'f', -1, 64), "request": "0"}})
		object["provider"] = route
		var e error
		body, e = json.Marshal(object)
		if e != nil {
			return Response{}, e
		}
	}
	request, e := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if e != nil {
		return Response{}, e
	}
	request.Header.Set("Authorization", "Bearer "+t.key)
	request.Header.Set("Content-Type", "application/json")
	if metadata.Beta != "" {
		request.Header.Set("Anthropic-Beta", metadata.Beta)
	}
	if metadata.Version != "" {
		request.Header.Set("Anthropic-Version", metadata.Version)
	}
	response, e := t.do(request)
	if e != nil {
		return Response{}, e
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return Response{}, errors.New("provider outcome unverified")
	}
	media, _, mediaErr := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if mediaErr != nil || media != "text/event-stream" || response.Header.Get("Content-Encoding") != "" {
		return Response{}, errors.New("unencoded native SSE required")
	}
	id, e := GenerationIdentity(response.Header)
	if e != nil {
		return Response{}, e
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if e != nil || len(raw) == 0 || len(raw) > 4<<20 {
		return Response{}, errors.New("complete bounded provider body required")
	}
	if e := validateNativeStream(raw, t.model); e != nil {
		return Response{}, e
	}
	return Response{raw, id}, nil
}

// Reconcile retains the exact boundary-admitted token reservation. Neither a
// model-owned body nor provider counters can lower this unverified token bound.
func (t *NativeTransport) Reconcile(ctx context.Context, id string) (Receipt, error) {
	reservedTokens, ok := ctx.Value(reservationKey{}).(int)
	if !ok || reservedTokens < 1 {
		return Receipt{}, errors.New("boundary token reservation required")
	}
	receipt, e := t.reconcile(ctx, id)
	if e != nil {
		return Receipt{}, e
	}
	if receipt.Tokens > reservedTokens {
		return Receipt{}, errors.New("reported tokens exceed reservation")
	}
	receipt.Tokens = reservedTokens
	return receipt, nil
}
func (t *NativeTransport) reconcile(ctx context.Context, id string) (Receipt, error) {
	header := http.Header{}
	header.Set("X-Generation-Id", id)
	if _, e := GenerationIdentity(header); e != nil {
		return Receipt{}, e
	}
	request, e := http.NewRequestWithContext(ctx, "GET", t.base+"/generation?id="+url.QueryEscape(id), nil)
	if e != nil {
		return Receipt{}, e
	}
	request.Header.Set("Authorization", "Bearer "+t.key)
	response, e := t.do(request)
	if e != nil {
		return Receipt{}, e
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return Receipt{}, errors.New("billed generation receipt unavailable")
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return Receipt{}, errors.New("complete billed receipt required")
	}
	receipt, e := ParseGenerationReceipt(raw, id, t.model, t.provider)
	if e != nil {
		return Receipt{}, e
	}
	// Native cache/reasoning token inclusion is unresolved. Reserve full allowance
	// conservatively: this transport cannot release tokens on an unverified base
	// count. Reconcile replaces Tokens with the admitted full reserve.
	return receipt, nil
}

// SetPricingPins fixes request routing safeguards from reviewed controller policy,
// never an agent-supplied provider object. Original messages/tools stay intact.
func (t *NativeTransport) SetPricingPins(p PricePolicy) error {
	if _, e := p.Admission(); e != nil {
		return e
	}
	if p.Model != t.model {
		return errors.New("pricing model mismatch")
	}
	copy := p
	t.pricing = &copy
	return nil
}
