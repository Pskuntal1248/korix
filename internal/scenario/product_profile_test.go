package scenario

import "testing"

func TestMiniSREProductReplyProfileKeepsExplicitAggregateLimits(t *testing.T) {
	s := parse(t, base)
	s.Agent.Tools = append(s.Agent.Tools, "llm")
	s.Agent.LLM = &AgentLLM{Endpoint: "https://provider.invalid/chat", Model: "reviewed", KeyEnv: "PROVIDER_KEY", MaxCalls: 83, MaxTokens: 65536, MaxTotalTokens: 1000000, MaxCostUSD: .05, InPricePerM: 1, OutPricePerM: 1}
	if s.Validate() == nil {
		t.Fatal("large reply accepted without opt-in product profile")
	}
	s.Agent.LLM.ProductProfile = "sregym-mini-sre"
	s.Agent.MaxSteps = 100
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	if s.Agent.LLM.MaxCostUSD != .05 || s.Agent.LLM.MaxTotalTokens != 1000000 {
		t.Fatal("profile changed allowance")
	}
	s.Agent.LLM.MaxTotalTokens = 0
	if s.Validate() == nil {
		t.Fatal("implicit aggregate grant accepted")
	}
}

func TestStratusBaseGraphProfileRequiresExplicitBoundsWithoutReplyGrowth(t *testing.T) {
	s := parse(t, base)
	s.Agent.Tools = append(s.Agent.Tools, "llm")
	s.Agent.MaxSteps = 40
	s.Agent.LLM = &AgentLLM{ProductProfile: "sregym-stratus", Endpoint: "https://provider.invalid/chat", Model: "reviewed", KeyEnv: "PROVIDER_KEY", MaxCalls: 40, MaxTokens: 4096, MaxTotalTokens: 1000000, MaxCostUSD: .05, InPricePerM: 1, OutPricePerM: 1}
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	s.Agent.LLM.MaxTokens = 65536
	if s.Validate() == nil {
		t.Fatal("unmapped Stratus reply growth accepted")
	}
	s.Agent.LLM.MaxTokens = 4096
	s.Agent.MaxSteps = 0
	if s.Validate() == nil {
		t.Fatal("missing stage bound accepted")
	}
}
