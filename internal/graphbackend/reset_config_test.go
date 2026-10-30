package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"strings"
	"testing"
)

func TestResetConfigurationReadsEveryActualService(t *testing.T) {
	hash := "sha256:" + strings.Repeat("a", 64)
	drift := false
	networkDrift := false
	x := func(_ context.Context, args ...string) (string, error) {
		if args[0] == "network" && len(args) > 3 && args[1] == "inspect" {
			raw := `{"labels":{"korix.run":"reset-test-1234","korix.managed":"true","korix.role":"network"},"driver":"bridge","scope":"local","internal":true,"attachable":false,"ingress":false,"ipv6":false,"options":{},"ipam_driver":"default","ipam_options":null}`
			if networkDrift {
				raw = strings.Replace(raw, `"internal":true`, `"internal":false`, 1)
			}
			return raw, nil
		}
		if args[0] == "port" {
			return "127.0.0.1:12345", nil
		}
		if args[0] == "container" && args[3] == dockercli.ResetConfigFormat {
			value := "baseline"
			if drift && strings.HasSuffix(args[4], "-db") {
				value = "changed"
			}
			return fmt.Sprintf(`{"image":%q,"labels":{"korix.run":"reset-test-1234","korix.managed":"true","korix.role":"app"},"env":["VALUE=%s"],"entrypoint":null,"cmd":null,"user":"","workdir":""}`, hash, value), nil
		}
		if args[0] == "container" && args[3] == dockercli.InvariantFormat {
			return `{"image":"` + hash + `","memory":268435456,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"korix-net-reset-test-1234","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
		}
		if args[0] == "container" || args[0] == "image" {
			return hash, nil
		}
		return "", nil
	}
	children := map[string]*dockerbackend.Backend{}
	for _, id := range []string{"api", "db"} {
		child := &dockerbackend.Backend{RunID: "reset-test-1234", NetworkOverride: "korix-net-reset-test-1234", ServiceID: id, Exec: x}
		if e := child.Setup(context.Background(), &scenario.Scenario{App: scenario.App{Image: "app:test", Port: 8080}}); e != nil {
			t.Fatal(e)
		}
		children[id] = child
	}
	b := &Backend{RunID: "reset-test-1234", Exec: x, primary: children["api"], services: children, order: []string{"db", "api"}}
	before, e := b.ReadResetConfiguration(context.Background())
	if e != nil || len(before) != 2 {
		t.Fatal(before, e)
	}
	topology, e := b.ReadResetTopology(context.Background())
	if e != nil || len(topology) != 4 {
		t.Fatal("actual service topology unavailable", e)
	}
	networkDrift = true
	changedTopology, e := b.ReadResetTopology(context.Background())
	if e != nil || changedTopology["network-app"] == topology["network-app"] {
		t.Fatal("actual network policy drift lost", e)
	}
	drift = true
	after, e := b.ReadResetConfiguration(context.Background())
	if e != nil || after["service-api"] != before["service-api"] || after["service-db"] == before["service-db"] {
		t.Fatal("secondary startup config drift lost", e)
	}
	b.order = []string{"api", "api"}
	if _, e = b.ReadResetConfiguration(context.Background()); e == nil {
		t.Fatal("duplicate service accepted")
	}
}
