package dockerbackend

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strings"
	"testing"
)

func TestAppMetricsOwnedNumericSampleFailClosed(t *testing.T) {
	for _, mode := range []string{"ok", "wrong-owner", "wrong-role", "stopped", "wrong-id", "nan", "inf", "bad-memory", "bad-pids", "oversize", "bad-limits"} {
		t.Run(mode, func(t *testing.T) {
			b := &Backend{RunID: "metrics-test", name: "korix-app-metrics-test"}
			id := strings.Repeat("a", 64)
			calls := 0
			b.Exec = func(_ context.Context, a ...string) (string, error) {
				calls++
				if a[0] == "container" {
					if a[3] != dockercli.MetricsInspectFormat || a[4] != b.name {
						t.Fatal(a)
					}
					labels := dockercli.Labels(b.RunID, "app")
					if mode == "wrong-owner" {
						labels[dockercli.LabelRun] = "other"
					}
					if mode == "wrong-role" {
						labels[dockercli.LabelRole] = "agent"
					}
					memory := 268435456
					if mode == "bad-limits" {
						memory = 0
					}
					raw, _ := json.Marshal(map[string]any{"id": id, "labels": labels, "running": mode != "stopped", "memory": memory, "nano_cpus": 0, "pids_limit": 0})
					return string(raw), nil
				}
				if strings.Join(a, " ") != "stats --no-stream --no-trunc --format "+dockercli.MetricsSampleFormat+" "+id {
					t.Fatal(a)
				}
				v := map[string]string{"id": id, "cpu": "12.5%", "memory": "2MiB / 256MiB", "pids": "3"}
				switch mode {
				case "wrong-id":
					v["id"] = strings.Repeat("b", 64)
				case "nan":
					v["cpu"] = "NaN%"
				case "inf":
					v["cpu"] = "Inf%"
				case "bad-memory":
					v["memory"] = "secret"
				case "bad-pids":
					v["pids"] = "-1"
				case "oversize":
					return strings.Repeat("s", 3000), nil
				}
				raw, _ := json.Marshal(v)
				return string(raw), nil
			}
			out, e := b.AppMetrics(context.Background())
			if mode == "ok" {
				if e != nil || !strings.Contains(out, `"memory_usage_bytes":2097152`) || !strings.Contains(out, `"configured_nano_cpus":0`) || strings.Contains(out, id) {
					t.Fatal(out, e)
				}
			} else if e == nil || out != "" {
				t.Fatal(out, e)
			}
			if (mode == "wrong-owner" || mode == "wrong-role" || mode == "stopped" || mode == "bad-limits") && calls != 1 {
				t.Fatal("unverified container sampled", calls)
			}
		})
	}
	b := &Backend{}
	if _, e := b.AppMetrics(context.Background()); e == nil {
		t.Fatal("metrics before setup")
	}
}
