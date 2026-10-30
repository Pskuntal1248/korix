package gateway

import (
	"context"
	"testing"
)

type preflightBroker struct {
	fakeBroker
	modes []string
}

func (b *preflightBroker) CompletePreflight(_ context.Context, mode string) (string, error) {
	b.modes = append(b.modes, mode)
	return `{"role":"assistant","content":"ok"}`, nil
}
func TestFixedPreflightModesUseNormalGatewayBudgetAndNoApplicationDispatch(t *testing.T) {
	b := &preflightBroker{}
	s, _ := llmSrv(t, Limits{MaxLLMCalls: 2}, b)
	for _, mode := range []string{"text", "tool"} {
		code, r := s.Do(context.Background(), Request{Tool: ToolLLM, Args: map[string]string{"preflight": mode}})
		if code != 200 || !r.OK {
			t.Fatal(code, r)
		}
	}
	if len(b.modes) != 2 {
		t.Fatal("missing model calls")
	}
	if code, _ := s.Do(context.Background(), Request{Tool: ToolLLM, Args: map[string]string{"preflight": "tool"}}); code != 429 {
		t.Fatal("probe bypassed call budget")
	}
	if code, _ := s.Do(context.Background(), Request{Tool: ToolLLM, Args: map[string]string{"preflight": "other"}}); code == 200 {
		t.Fatal("arbitrary preflight mode")
	}
}
