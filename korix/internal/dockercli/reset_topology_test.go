package dockercli

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestResetTopologyNormalizesOwnedNamesOnly(t *testing.T) {
	read := func(run, network, volume, kind string, cpu int) (string, error) {
		raw := fmt.Sprintf(`{"image":"sha256:%s","memory":256,"nano_cpus":%d,"pids":32,"readonly":true,"privileged":false,"network_mode":%q,"cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}
network %q
mount %q %q "/data" true`, strings.Repeat("a", 64), cpu, network, network, kind, volume)
		return ResetTopologyDigest(context.Background(), func(context.Context, ...string) (string, error) { return raw, nil }, "owned", run)
	}
	first, e := read("run-12345678", "korix-net-run-12345678", "korix-run-12345678-data", "volume", 1000)
	if e != nil {
		t.Fatal(e)
	}
	second, e := read("next-12345678", "korix-net-next-12345678", "korix-next-12345678-data", "volume", 1000)
	if e != nil || first != second {
		t.Fatal("fresh identity changed topology digest", e)
	}
	changed, e := read("run-12345678", "korix-net-run-12345678", "korix-run-12345678-other", "volume", 1000)
	if e != nil || first == changed {
		t.Fatal("logical volume drift lost", e)
	}
	changed, e = read("run-12345678", "korix-net-run-12345678", "korix-run-12345678-data", "volume", 500)
	if e != nil || first == changed {
		t.Fatal("resource drift lost", e)
	}
	for _, network := range []string{"host", "bridge", "korix-net-run-123456789", "korix-net-other-12345678"} {
		if _, e = read("run-12345678", network, "korix-run-12345678-data", "volume", 1000); e == nil {
			t.Fatal("unowned network accepted")
		}
	}
	for _, mount := range []struct{ volume, kind string }{{"korix-other-data", "volume"}, {"/host/path", "bind"}, {"", "unknown"}} {
		if _, e = read("run-12345678", "korix-net-run-12345678", mount.volume, mount.kind, 1000); e == nil {
			t.Fatal("unsupported/unowned mount accepted")
		}
	}
}
