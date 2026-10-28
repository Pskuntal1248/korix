package graphbackend

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"strings"
	"testing"
)

func TestServiceMetricsScopedTypedAndFailClosed(t *testing.T) {
	for _, mode := range []string{"ok", "wrong-owner", "stopped", "wrong-id", "bad-cpu", "bad-memory", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			b := NewOS("run-metrics-test", "unused", pol())
			b.ResourceReader = nil
			b.services = map[string]*dockerbackend.Backend{"db": {}}
			id := strings.Repeat("a", 64)
			calls := 0
			b.Exec = func(c context.Context, a ...string) (string, error) {
				calls++
				if a[0] == "container" {
					labels := map[string]string{"korix.run": b.RunID, "korix.managed": "true"}
					if mode == "wrong-owner" {
						labels["korix.run"] = "other"
					}
					raw, _ := json.Marshal(map[string]any{"id": id, "labels": labels, "memory": 268435456, "nano_cpus": 1000000000, "pids_limit": 32, "running": mode != "stopped"})
					return string(raw), nil
				}
				if strings.Join(a, " ") != "stats --no-stream --no-trunc --format "+metricsFormat+" "+id {
					t.Fatal(a)
				}
				v := map[string]string{"id": id, "cpu": "12.5%", "memory": "2MiB / 256MiB", "pids": "3"}
				switch mode {
				case "wrong-id":
					v["id"] = strings.Repeat("b", 64)
				case "bad-cpu":
					v["cpu"] = "NaN%"
				case "bad-memory":
					v["memory"] = "secret"
				case "oversized":
					return strings.Repeat("s", 3000), nil
				}
				raw, _ := json.Marshal(v)
				return string(raw), nil
			}
			if _, e := b.ServiceMetrics(context.Background(), "other"); e == nil || calls != 0 {
				t.Fatal("scope escaped")
			}
			out, e := b.ServiceMetrics(context.Background(), "db")
			if mode == "ok" {
				var v map[string]any
				if e != nil || json.Unmarshal([]byte(out), &v) != nil || v["memory_usage_bytes"] != float64(2097152) || v["cpu_percent"] != 12.5 || strings.Contains(out, id) {
					t.Fatal(out, e)
				}
			} else if e == nil || out != "" {
				t.Fatal(mode, out, e)
			}
		})
	}
}
