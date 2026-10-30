package graphbackend

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
)

func TestResetLogicalDataUsesReadOnlyPinnedOwnedHelper(t *testing.T) {
	for _, bad := range []string{"", "ownership", "image", "reply", "cleanup", "fixture", "unsetup", "unpinned"} {
		t.Run(bad, func(t *testing.T) {
			p, err := dataseed.Parse(strings.NewReader(`{"api_version":"korix/sqlite-fixture-v1alpha1","tables":[{"name":"records","columns":[{"name":"id","type":"INTEGER","primary_key":true}],"rows":[[1]]}]}`))
			if err != nil {
				t.Fatal(err)
			}
			hash := "sha256:" + strings.Repeat("a", 64)
			b := &Backend{RunID: "reset-test-1234", primary: &dockerbackend.Backend{}, helperImageID: hash, dataPlan: &dataseed.Plan{Config: dataseed.Config{Service: "db", Volume: "records", Database: "/data/db.sqlite"}, Mount: "/data", Prepared: p, FixtureSHA256: p.SHA256}}
			calls := []string{}
			b.Exec = func(_ context.Context, args ...string) (string, error) {
				calls = append(calls, strings.Join(args, " "))
				switch args[0] {
				case "volume":
					if bad == "ownership" {
						return "[]", nil
					}
					return `[{"Name":"korix-reset-test-1234-records","Labels":{"korix.run":"reset-test-1234","korix.managed":"true"}}]`, nil
				case "image", "container":
					if bad == "image" {
						return "bad", nil
					}
					return hash, nil
				case "run":
					line := strings.Join(args, " ")
					for _, want := range []string{"--network none", "--read-only", "volume-nocopy,readonly", hash} {
						if !strings.Contains(line, want) {
							t.Fatal(line)
						}
					}
					if strings.Contains(line, "python:3.12-alpine") {
						t.Fatal("mutable helper")
					}
					if bad == "reply" {
						return `{"verified":true,"passed":false}`, nil
					}
					return `{"verified":true,"passed":true}`, nil
				case "rm":
					if bad == "cleanup" {
						return "", errors.New("cleanup failure")
					}
				}
				return "", nil
			}
			if bad == "fixture" {
				b.dataPlan.FixtureSHA256 = strings.Repeat("b", 64)
			}
			if bad == "unsetup" {
				b.primary = nil
			}
			if bad == "unpinned" {
				b.helperImageID = ""
			}
			got, err := b.ReadResetLogicalData(context.Background())
			if bad == "" {
				if err != nil || got["db"] != p.SHA256 {
					t.Fatal(got, err)
				}
			} else if err == nil {
				t.Fatal("false reset success", bad)
			}
			if bad == "unsetup" && len(calls) != 0 {
				t.Fatal("effects before setup")
			}
		})
	}
}
