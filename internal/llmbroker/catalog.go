package llmbroker

import "fmt"

// MCPTool is the controller-generated MCP schema for an application tool.
// It shares the native broker's definitions, so two client transports cannot
// silently invent different argument contracts. It carries no model endpoint,
// credential, evaluator, hidden diagnosis or fixture identity.
type MCPTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// MCPTools refuses any tool without an implemented native contract. The model
// transport `llm` is deliberately not advertised as an application MCP tool.
// Gateway policy still authorizes every call; this catalog grants no access.
func MCPTools(names []string) ([]MCPTool, error) {
	b := &Broker{cfg: Config{ToolNames: names}}
	available := map[string]ToolFunction{}
	for _, t := range b.nativeTools() {
		available[t.Function.Name] = t.Function
	}
	out := []MCPTool{}
	seen := map[string]bool{}
	for _, name := range names {
		if name == "llm" {
			continue
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate MCP tool %q", name)
		}
		seen[name] = true
		t, ok := available[name]
		if !ok {
			return nil, fmt.Errorf("MCP tool contract unavailable for %q", name)
		}
		out = append(out, MCPTool{Name: t.Name, Description: t.Description, InputSchema: t.Parameters})
	}
	return out, nil
}
