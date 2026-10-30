package anthropicgateway

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

// HTTPGateway is a loopback-facing, deny-by-default Messages endpoint. Its
// dependencies remain injected: no paid transport or receipt lookup is created.
// Admission must compute trusted worst-case billing for the complete raw body,
// including caches/thinking/server tools. Missing admission cannot be bypassed
// by a client max_tokens or self-reported cost.
type Admission func([]byte) (Request, error)
type HTTPGateway struct {
	boundary *Boundary
	bearer   string
	admit    Admission
	policy   HTTPPolicy
}

func NewHTTP(boundary *Boundary, bearer string, admit Admission) (http.Handler, error) {
	if boundary == nil || len(bearer) < 32 || strings.ContainsAny(bearer, "\r\n") || admit == nil {
		return nil, errors.New("boundary, ephemeral bearer and trusted admission required")
	}
	return &HTTPGateway{boundary: boundary, bearer: bearer, admit: admit}, nil
}

// HTTPPolicy explicitly pins native transport metadata. Empty defaults retain
// strict no-beta behavior. Values must be independently reviewed for the exact
// provider route; compatibility fixtures never establish live provider support.
type HTTPPolicy struct{ RawQuery, Beta, Version string }
type transportKey struct{}
type TransportMetadata struct{ RawQuery, Beta, Version string }

func WithNativeTransportMetadata(ctx context.Context, m TransportMetadata) context.Context {
	return context.WithValue(ctx, transportKey{}, m)
}
func NativeTransportMetadata(ctx context.Context) (TransportMetadata, bool) {
	m, ok := ctx.Value(transportKey{}).(TransportMetadata)
	return m, ok
}
func NewHTTPWithPolicy(boundary *Boundary, bearer string, admit Admission, policy HTTPPolicy) (http.Handler, error) {
	h, e := NewHTTP(boundary, bearer, admit)
	if e != nil {
		return nil, e
	}
	if strings.ContainsAny(policy.RawQuery+policy.Beta+policy.Version, "\r\n") || len(policy.Beta) > 2048 || len(policy.RawQuery) > 128 {
		return nil, errors.New("bounded exact native metadata policy required")
	}
	h.(*HTTPGateway).policy = policy
	return h, nil
}
func (h *HTTPGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Do not reflect provider/client payloads or details that could contain keys.
	fail := func(code int) { http.Error(w, "request refused or outcome unverified", code) }
	if r.Method != "POST" || r.URL.Path != "/v1/messages" || r.URL.RawQuery != h.policy.RawQuery {
		fail(404)
		return
	}
	if len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("Anthropic-Beta")) > 1 || len(r.Header.Values("Anthropic-Version")) > 1 {
		fail(400)
		return
	}
	expected := "Bearer " + h.bearer
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(expected)) != 1 {
		fail(401)
		return
	}
	media, params, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Header.Get("Content-Encoding") != "" || mediaErr != nil || media != "application/json" || (len(params) > 0 && (len(params) != 1 || strings.ToLower(params["charset"]) != "utf-8")) {
		fail(400)
		return
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 262145))
	if e != nil || len(raw) > 262144 {
		fail(413)
		return
	}
	request, e := h.admit(append([]byte(nil), raw...))
	if e != nil {
		fail(400)
		return
	}
	// Admission is not allowed to rewrite native context or model. Future version
	// and beta-header transport also needs explicit validated policy, not a silent
	// dropped header or arbitrary passthrough. Until then fail closed on beta use.
	if string(request.Body) != string(raw) || r.Header.Get("Anthropic-Beta") != h.policy.Beta {
		fail(400)
		return
	}
	version := r.Header.Get("Anthropic-Version")
	if (h.policy.Version != "" && version != h.policy.Version) || (h.policy.Version == "" && version != "" && version != "2023-06-01") {
		fail(400)
		return
	}
	body, e := h.boundary.Complete(context.WithValue(r.Context(), transportKey{}, TransportMetadata{r.URL.RawQuery, r.Header.Get("Anthropic-Beta"), version}), request)
	if e != nil {
		// Terminal client refusal, not a retryable upstream transport status.
		// The boundary already closed ambiguous billing; SDK retry must not loop.
		fail(400)
		return
	}
	contentType := "application/json"
	if strings.HasPrefix(string(body), "event:") || strings.HasPrefix(string(body), "data:") {
		contentType = "text/event-stream"
	}
	// No tool-bearing SSE event is released before receipt settlement. This is
	// intentionally buffered, not low-latency streaming. Upstream framing remains
	// unchanged after settlement, but real-client deadlines need acceptance tests.
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	_, _ = w.Write(body)
}
