package anthropicgateway

import (
	"math"
	"strings"
	"testing"
)

func TestTrustedNativeAdmissionIncludesMaximumCacheAndThinkingWithoutRewriting(t *testing.T) {
	p := PricePolicy{Model: "anthropic/claude-sonnet-4", ContextTokens: 200000, MaxOutputTokens: 32000, InputUSDPerMillion: 3, CacheWriteUSDPerMillion: 6, OutputUSDPerMillion: 15}
	admit, e := p.Admission()
	if e != nil {
		t.Fatal(e)
	}
	raw := []byte(`{"model":"anthropic/claude-sonnet-4","max_tokens":32000,"stream":true,"thinking":{"type":"enabled","budget_tokens":31999},"messages":[{"role":"user","content":[{"type":"text","text":"exact private task","cache_control":{"type":"ephemeral"}}]}]}`)
	r, e := admit(raw)
	if e != nil || math.Abs(r.WorstUSD-1.68) > .0000001 || r.WorstTokens != 232000 || string(r.Body) != string(raw) {
		t.Fatal(r, e)
	}
	for _, bad := range []string{strings.Replace(string(raw), `"max_tokens":32000`, `"max_tokens":32001`, 1), strings.Replace(string(raw), `"type":"text"`, `"type":"image"`, 1), strings.Replace(string(raw), `"stream":true`, `"stream":true,"speed":"fast"`, 1), strings.Replace(string(raw), `"budget_tokens":31999`, `"budget_tokens":32000`, 1), strings.Replace(string(raw), `"messages":`, `"tools":[{"type":"web_search_20250305","name":"web_search"}],"messages":`, 1)} {
		if _, e := admit([]byte(bad)); e == nil {
			t.Fatal("unpriced request admitted")
		}
	}
	if p.InputUSDPerMillion != 3 {
		t.Fatal("policy changed")
	}
}
