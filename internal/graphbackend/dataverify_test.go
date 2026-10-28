package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"strings"
	"testing"
)

func TestDataOracleReadOnlyOwnedVolumeNoAppPaths(t *testing.T) {
	for _, bad := range []string{"", "ownership", "identity", "remove", "reply"} {
		t.Run(bad, func(t *testing.T) {
			p, e := dataseed.Parse(strings.NewReader(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[1]]}]}`))
			if e != nil {
				t.Fatal(e)
			}
			b := NewOS("run-12345678", "unused", pol())
			b.dataPlan = &dataseed.Plan{Config: dataseed.Config{Service: "db", Volume: "records", Database: "/data/db.sqlite"}, Mount: "/data", Prepared: p}
			calls := []string{}
			b.Exec = func(_ context.Context, a ...string) (string, error) {
				line := strings.Join(a, " ")
				calls = append(calls, line)
				switch a[0] {
				case "volume":
					if bad == "ownership" {
						return `[]`, nil
					}
					return `[{"Name":"korix-run-12345678-records","Labels":{"korix.run":"run-12345678","korix.managed":"true"}}]`, nil
				case "container":
					if bad == "identity" {
						return "bad", nil
					}
					return "sha256:" + strings.Repeat("a", 64), nil
				case "rm":
					if bad == "remove" {
						return "", fmt.Errorf("remove failed")
					}
				case "run":
					if !strings.Contains(line, "--network none") || !strings.Contains(line, "dst=/data,volume-nocopy,readonly") || strings.Contains(line, "run -d") || !strings.Contains(line, "--read-only") {
						t.Fatal(line)
					}
					if bad == "reply" {
						return `{"verified":false}`, nil
					}
					return `{"verified":true,"passed":true,"tables_checked":1}`, nil
				}
				return "", nil
			}
			v, e := b.VerifySeededData(context.Background())
			if bad == "" {
				if e != nil || !v.Passed || len(b.Images) != 1 {
					t.Fatal(v, e)
				}
			} else if e == nil {
				t.Fatal("false success", bad, v)
			}
			if bad == "ownership" && len(calls) != 1 {
				t.Fatal("helper before ownership", calls)
			}
		})
	}
}
