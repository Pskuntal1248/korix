package graphbackend

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
)

// Simulates ONLY Docker's selected declared-env template. App HTTP/process/data
// behavior continues through each owning native test; no real Docker claim.
func trackDeclaredEnvironmentFake(b *Backend) {
	original := b.Exec
	envs := map[string][]string{}
	b.Exec = func(c context.Context, a ...string) (string, error) {
		if a[0] == "run" {
			name := ""
			values := []string{}
			for i, arg := range a {
				if i+1 < len(a) {
					if arg == "--name" {
						name = a[i+1]
					}
					if arg == "-e" {
						values = append(values, a[i+1])
					}
				}
			}
			envs[name] = values
		}
		if len(a) > 4 && a[0] == "container" && a[1] == "inspect" && a[3] == dockerbackend.RunningStateFormat {
			return `{"running":true}`, nil
		}
		if len(a) > 4 && a[0] == "container" && a[1] == "inspect" && strings.HasPrefix(a[3], "{{range .Config.Env}}") {
			out := ""
			for _, entry := range envs[a[len(a)-1]] {
				k, _, _ := strings.Cut(entry, "=")
				quoted, _ := json.Marshal(k)
				if strings.Contains(a[3], string(quoted)) {
					v, _ := json.Marshal(entry)
					out += string(v) + "\n"
				}
			}
			return out, nil
		}
		return original(c, a...)
	}
}
func TestDeclaredEnvironmentFinalAndFaultException(t *testing.T) {
	b := NewOS("run-12345678", "unused", pol())
	service := dockerbackend.NewOS(b.RunID, "unused")
	actual := "db"
	service.Exec = func(context.Context, ...string) (string, error) { return `"DB_HOST=` + actual + `"`, nil }
	b.services = map[string]*dockerbackend.Backend{"api": service}
	b.Prepared = &application.ComposePlan{Application: application.Prepared{Services: []application.Service{{ID: "api", Environment: map[string]string{"DB_HOST": "db"}}}}}
	ok, e := b.verifyDeclaredEnvironment(context.Background(), false)
	if e != nil || !ok {
		t.Fatal(ok, e)
	}
	actual = "wrong"
	ok, e = b.verifyDeclaredEnvironment(context.Background(), false)
	if e != nil || ok {
		t.Fatal(ok, e)
	}
	b.envFaultValues = map[string]map[string]string{"api": {"DB_HOST": "wrong"}}
	ok, e = b.verifyDeclaredEnvironment(context.Background(), true)
	if e != nil || !ok {
		t.Fatal(ok, e)
	}
	ok, e = b.verifyDeclaredEnvironment(context.Background(), false)
	if e != nil || ok {
		t.Fatal(ok, e)
	}
}
