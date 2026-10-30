package scenario

import (
	"math"
	"testing"
)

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

func TestLocalCLIProfilesRequireExplicitAggregateWithoutReplyGrowth(t *testing.T) {
	for _, family := range []string{"codex", "copilot", "geminicli", "opencode"} {
		t.Run(family, func(t *testing.T) {
			s := parse(t, base)
			s.Agent.Tools = append(s.Agent.Tools, "llm")
			s.Agent.MaxSteps = 80
			s.Agent.LLM = &AgentLLM{ProductProfile: "sregym-" + family, Endpoint: "https://provider.invalid/chat", Model: "reviewed", KeyEnv: "PROVIDER_KEY", MaxCalls: 80, MaxTokens: 4096, MaxTotalTokens: 1000000, MaxCostUSD: .05, InPricePerM: 1, OutPricePerM: 1}
			if err := s.Validate(); err != nil {
				t.Fatal(err)
			}
			s.Agent.LLM.MaxTokens = 65536
			if s.Validate() == nil {
				t.Fatal("unreviewed reply growth")
			}
			s.Agent.LLM.MaxTokens = 4096
			s.Agent.LLM.MaxTotalTokens = 0
			if s.Validate() == nil {
				t.Fatal("missing aggregate tokens")
			}
		})
	}
}

func TestLLMPricesAndCapMustBeFinite(t *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, field := range []string{"input", "output", "cap"} {
			s := parse(t, base)
			s.Agent.Tools = append(s.Agent.Tools, "llm")
			s.Agent.LLM = &AgentLLM{Endpoint: "https://provider.invalid/chat", Model: "reviewed", KeyEnv: "PROVIDER_KEY", MaxCostUSD: .05, InPricePerM: 1, OutPricePerM: 1}
			if err := s.Validate(); err != nil {
				t.Fatal(err)
			}
			switch field {
			case "input":
				s.Agent.LLM.InPricePerM = value
			case "output":
				s.Agent.LLM.OutPricePerM = value
			case "cap":
				s.Agent.LLM.MaxCostUSD = value
			}
			if s.Validate() == nil {
				t.Fatalf("accepted non-finite %s", field)
			}
		}
	}
}

func TestOperatorRunPolicyDoesNotInheritDeveloperArtificialCeilings(t *testing.T) {
	s := parse(t, base)
	s.Agent.Tools = append(s.Agent.Tools, "llm")
	s.Agent.MaxSteps = 1000
	s.Agent.LLM = &AgentLLM{RunScope: "operator-run", ModelContextTokens: 200000, ModelMaxOutputTokens: 64000, MaxCalls: 1000, MaxTokens: 32000, MaxTotalTokens: 5000000, MaxCostUSD: 25, Endpoint: "https://provider.invalid/chat", Model: "operator-reviewed", KeyEnv: "PRIVATE_KEY", InPricePerM: 1, OutPricePerM: 2}
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	s.Agent.LLM.RunScope = "developer-test"
	if s.Validate() == nil {
		t.Fatal("operator allowance leaked into developer scope")
	}
	s.Agent.LLM.RunScope = "operator-run"
	s.Agent.LLM.ModelContextTokens = 0
	if s.Validate() == nil {
		t.Fatal("missing model context accepted")
	}
	s.Agent.LLM.ModelContextTokens = 200000
	s.Agent.LLM.MaxTotalTokens = 0
	if s.Validate() == nil {
		t.Fatal("implicit aggregate allowance accepted")
	}
}

func TestExplicitNativeClaudeProductRouteIsSelectableWithoutDeveloperCeiling(t *testing.T) {
	s := parse(t, base)
	s.Agent.Tools = append(s.Agent.Tools, "llm")
	s.Agent.MaxSteps = 1000
	s.Agent.LLM = &AgentLLM{ProductProfile: "sregym-claudecode", RunScope: "operator-run", NativeEnvelope: "full-client", ModelContextTokens: 200000, ModelMaxOutputTokens: 64000, Endpoint: "https://openrouter.ai/api/v1/chat/completions", Model: "anthropic/claude-sonnet-4", Provider: "Anthropic", KeyEnv: "OPENROUTER_API_KEY", MaxCalls: 300, MaxTokens: 32000, MaxTotalTokens: 10000000, MaxCostUSD: 10, InPricePerM: 1, OutPricePerM: 1, NativeMessages: &NativeMessages{ContextTokens: 200000, MaxOutputTokens: 64000, CacheWritePricePerM: 2, Version: "2023-06-01"}}
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	s.Agent.LLM.NativeMessages.ContextTokens = 100000
	if s.Validate() == nil {
		t.Fatal("native/model context mismatch accepted")
	}
}
