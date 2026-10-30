package gateway

import (
	"context"
	"strings"
	"testing"
)

type telemetryExec struct {
	fakeExec
	service, path, reply string
	err                  error
}

func (e *telemetryExec) ServiceHTTPGet(_ context.Context, id, path string) (string, error) {
	e.service = id
	e.path = path
	return e.reply, e.err
}
func TestRunOwnedTelemetryRoutesAndCompleteness(t *testing.T) {
	e := &telemetryExec{reply: `{"status":200,"body":"{\"data\":[]}","truncated":false}`}
	s := &Server{Exec: e, AllowedServices: map[string]bool{"metrics": true, "traces": true}, Telemetry: TelemetryRoutes{"metrics", "traces"}}
	cases := []struct {
		n               string
		a               map[string]string
		service, prefix string
	}{{"get_metrics", map[string]string{"query": "up{job=\"app\"}"}, "metrics", "/api/v1/query?query="}, {"get_traces", map[string]string{"service": "app", "last_n_minutes": "5"}, "traces", "/api/traces?service=app&lookback=5m&limit=20"}, {"get_services", map[string]string{}, "traces", "/api/services"}, {"get_operations", map[string]string{"service": "app"}, "traces", "/api/services/app/operations"}, {"get_dependency_graph", map[string]string{"last_n_minutes": "5"}, "traces", "/api/dependencies?endTs="}}
	for _, c := range cases {
		r := Request{c.n, c.a}
		if e := checkTelemetry(r); e != nil {
			t.Fatal(e)
		}
		out, err := s.dispatch(context.Background(), r)
		if err != nil || out != `{"data":[]}` || e.service != c.service || !strings.HasPrefix(e.path, c.prefix) {
			t.Fatal(c, out, err, e.path)
		}
	}
	r := Request{"get_services", map[string]string{}}
	e.reply = `{"status":200,"body":"{}","truncated":true}`
	if _, err := s.dispatch(context.Background(), r); err == nil {
		t.Fatal("truncation accepted")
	}
	s.Telemetry.JaegerService = "outside"
	if _, err := s.dispatch(context.Background(), r); err == nil {
		t.Fatal("outside route")
	}
	for _, r := range []Request{{"get_services", map[string]string{"url": "http://outside"}}, {"get_traces", map[string]string{"service": "app", "last_n_minutes": "61"}}, {"get_metrics", map[string]string{"query": "up", "host": "outside"}}} {
		if checkTelemetry(r) == nil {
			t.Fatal("invalid telemetry accepted", r)
		}
	}
}
func TestPrometheusAlertsUsesSameRunOwnedRoute(t *testing.T) {
	e := &telemetryExec{reply: `{"status":200,"body":"{\"status\":\"success\",\"data\":{\"alerts\":[]}}","truncated":false}`}
	s := &Server{Exec: e, AllowedServices: map[string]bool{"metrics": true}, Telemetry: TelemetryRoutes{PrometheusService: "metrics"}}
	r := Request{Tool: "get_alerts", Args: map[string]string{}}
	if checkTelemetry(r) != nil {
		t.Fatal("catalog mismatch")
	}
	if _, err := s.dispatch(context.Background(), r); err != nil || e.service != "metrics" || e.path != "/api/v1/alerts" {
		t.Fatal(e.path, err)
	}
}
