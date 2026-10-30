package gateway

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestProviderClassificationSurvivesActualGatewayAudit(t *testing.T) {
	for _, class := range []string{"no_endpoints_data_policy", "no_endpoints_parameters", "no_endpoints_provider", "no_endpoints", "not_found", "unclassified"} {
		b := &fakeBroker{err: fmt.Errorf("llmbroker: provider returned status 404 (class=%s; billing=unknown)", class)}
		s, lines := llmSrv(t, Limits{}, b)
		_, reply := s.Do(context.Background(), Request{Tool: "llm", Args: map[string]string{"prompt": "private prompt"}})
		if strings.Contains(reply.Error, class) {
			t.Fatal("class disclosed to agent")
		}
		audit := strings.Join(*lines, "\n")
		if !strings.Contains(audit, "class="+class+"; billing=unknown") {
			t.Fatalf("classification lost %s: %s", class, audit)
		}
	}
}
