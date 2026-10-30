package scenario

import (
	"strings"
	"testing"
)

func llmScenario(t *testing.T, tools string, llm string) *Scenario {
	t.Helper()
	y := strings.Replace(agentBlock, "TOOLS", tools, 1)
	y = strings.Replace(y, "LLM", llm, 1)
	old := "agent: {runtime: python, entrypoint: a.py, tools: [shell, submit]}\n"
	if !strings.Contains(base, old) {
		t.Fatal("base changed")
	}
	return parse(t, strings.Replace(base, old, strings.TrimPrefix(y, "\n"), 1))
}

const agentBlock = `
agent:
  runtime: command
  entrypoint: python /agent/a.py
  build: {context: agent}
  tools: TOOLS
LLM
`

func TestLLMBlockValidation(t *testing.T) {
	good := "  llm: {endpoint: 'https://api.example.com/v1/chat/completions', model: m1, keyEnv: MY_KEY, inPricePerM: 0.1, outPricePerM: 0.4, maxCostUSD: 0.05}"
	cases := []struct {
		name, tools, llm, want string
	}{
		{"ok", "[get_env, llm, submit]", good, ""},
		{"tool without block", "[get_env, llm, submit]", "", "needs an agent.llm"},
		{"block without tool", "[get_env, submit]", good, "does not include llm"},
		{"http endpoint", "[llm, submit]", "  llm: {endpoint: 'http://x.com/v1', model: m, keyEnv: K, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 1}", "https"},
		{"creds in url", "[llm, submit]", "  llm: {endpoint: 'https://u:p@x.com/v1', model: m, keyEnv: K, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 1}", "https"},
		{"key itself", "[llm, submit]", "  llm: {endpoint: 'https://x.com/v1', model: m, keyEnv: 'sk-abc 123', inPricePerM: 1, outPricePerM: 1, maxCostUSD: 1}", "NAME"},
		{"no model", "[llm, submit]", "  llm: {endpoint: 'https://x.com/v1', keyEnv: K, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 1}", "model"},
		{"no prices", "[llm, submit]", "  llm: {endpoint: 'https://x.com/v1', model: m, keyEnv: K, maxCostUSD: 1}", "required"},
		{"cap too big", "[llm, submit]", "  llm: {endpoint: 'https://x.com/v1', model: m, keyEnv: K, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 50}", "above 5"},
		{"huge budget", "[llm, submit]", "  llm: {endpoint: 'https://x.com/v1', model: m, keyEnv: K, maxCalls: 9999, inPricePerM: 1, outPricePerM: 1, maxCostUSD: 1}", "maxCalls"},
	}
	for _, c := range cases {
		err := llmScenario(t, c.tools, c.llm).Validate()
		if c.want == "" && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: want %q got %v", c.name, c.want, err)
		}
	}
}
