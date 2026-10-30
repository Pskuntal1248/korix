package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// TelemetryRoutes select only admitted run-owned graph services. No caller URL,
// credentials or external host is accepted. Reads count as ordinary engine steps.
type TelemetryRoutes struct{ PrometheusService, JaegerService string }

func telemetryTool(n string) bool {
	switch n {
	case "get_alerts", "get_metrics", "get_traces", "get_services", "get_operations", "get_dependency_graph":
		return true
	}
	return false
}
func checkTelemetry(r Request) error {
	if r.Tool == "get_services" || r.Tool == "get_alerts" {
		if len(r.Args) != 0 {
			return deny("no service listing selectors")
		}
		return nil
	}
	if r.Tool == "get_metrics" {
		if len(r.Args) != 1 || len(r.Args["query"]) < 1 || len(r.Args["query"]) > 2048 {
			return deny("bounded metric query required")
		}
		return nil
	}
	count := 1
	if r.Tool == "get_traces" {
		count = 2
	}
	if len(r.Args) != count {
		return deny("fixed telemetry fields required")
	}
	if r.Tool != "get_dependency_graph" && !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,127}$`).MatchString(r.Args["service"]) {
		return deny("bounded telemetry service required")
	}
	if r.Tool != "get_operations" {
		n, e := strconv.Atoi(r.Args["last_n_minutes"])
		if e != nil || n < 1 || n > 60 {
			return deny("telemetry lookback 1..60 required")
		}
	}
	return nil
}
func (s *Server) telemetry(ctx context.Context, r Request) (string, error) {
	adapter, ok := s.Exec.(interface {
		ServiceHTTPGet(context.Context, string, string) (string, error)
	})
	if !ok {
		return "", errNotBuilt
	}
	id := s.Telemetry.JaegerService
	path := "/api/services"
	if r.Tool == "get_alerts" {
		id = s.Telemetry.PrometheusService
		path = "/api/v1/alerts"
	}
	if r.Tool == "get_metrics" {
		id = s.Telemetry.PrometheusService
		path = "/api/v1/query?query=" + url.QueryEscape(r.Args["query"])
	}
	if r.Tool == "get_operations" {
		path = "/api/services/" + url.PathEscape(r.Args["service"]) + "/operations"
	}
	if r.Tool == "get_traces" {
		n, _ := strconv.Atoi(r.Args["last_n_minutes"])
		path = "/api/traces?service=" + url.QueryEscape(r.Args["service"]) + "&lookback=" + strconv.Itoa(n) + "m&limit=20"
	}
	if r.Tool == "get_dependency_graph" {
		n, _ := strconv.Atoi(r.Args["last_n_minutes"])
		path = fmt.Sprintf("/api/dependencies?endTs=%d&lookback=%d", time.Now().UnixMilli(), n*60000)
	}
	if id == "" || !s.AllowedServices[id] {
		return "", errors.New("explicit run-owned telemetry route required")
	}
	raw, e := adapter.ServiceHTTPGet(ctx, id, path)
	if e != nil {
		return "", e
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &fields) != nil || len(fields) != 3 || fields["status"] == nil || fields["body"] == nil || fields["truncated"] == nil {
		return "", errors.New("exact telemetry response required")
	}
	var result struct {
		Status    int    `json:"status"`
		Body      string `json:"body"`
		Truncated bool   `json:"truncated"`
	}
	if len(raw) > 16384 || json.Unmarshal([]byte(raw), &result) != nil || result.Status != 200 || result.Truncated || !json.Valid([]byte(result.Body)) {
		return "", errors.New("complete telemetry JSON unavailable")
	}
	return result.Body, nil
}
