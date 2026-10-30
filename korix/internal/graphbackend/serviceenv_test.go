package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServiceEnvRepairsOnlyAllowedDependencyRetainsImageVolumes(t *testing.T) {
	r, s := fixture(t, model)
	s.Agent = &scenario.Agent{AllowedServices: []string{"db"}, ServiceEnvKeys: map[string][]string{"db": {"MODE"}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	b := NewOS("run-12345678", r, pol())
	events := []string{}
	value := "broken"
	b.Exec = func(_ context.Context, a ...string) (string, error) {
		line := strings.Join(a, " ")
		events = append(events, line)
		if a[0] == "container" || a[0] == "image" {
			if a[3] == dockercli.InvariantFormat {
				return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
			}
			return "sha256:" + strings.Repeat("b", 64), nil
		}
		if a[0] == "port" {
			return strings.TrimPrefix(srv.URL, "http://"), nil
		}
		if a[0] == "run" {
			for i, v := range a {
				if v == "-e" && strings.HasPrefix(a[i+1], "MODE=") {
					value = strings.TrimPrefix(a[i+1], "MODE=")
				}
			}
		}
		if a[0] == "inspect" {
			return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "MODE="+value), nil
		}
		return "", nil
	}
	if e := b.Setup(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	events = nil
	for _, pair := range [][2]string{{"api", "MODE"}, {"db", "OTHER"}, {"outside", "MODE"}} {
		if _, e := b.SetServiceEnv(context.Background(), pair[0], pair[1], "fixed"); e == nil || len(events) > 0 {
			t.Fatal(pair, e, events)
		}
	}
	note, e := b.SetServiceEnv(context.Background(), "db", "MODE", "fixed")
	if e != nil || value != "fixed" || strings.Contains(note, "fixed") {
		t.Fatal(note, e)
	}
	joined := strings.Join(events, "\n")
	if strings.Contains(joined, "-api") || strings.Contains(joined, "volume create") || !strings.Contains(joined, "src=korix-run-12345678-records,dst=/data") || !strings.Contains(joined, "sha256:"+strings.Repeat("b", 64)) {
		t.Fatal(joined)
	}
}
