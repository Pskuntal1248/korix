package dockercli

import (
	"context"
	"strings"
	"testing"
)

func TestInvariantProjectionFieldsAndOrder(t *testing.T) {
	base := `{"image":"sha256:` + strings.Repeat("a", 64) + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`
	snapshot := func(raw string) (string, error) {
		return InvariantSnapshot(context.Background(), func(_ context.Context, a ...string) (string, error) {
			if a[0] != "container" || a[3] != InvariantFormat || a[4] != "owned" {
				t.Fatal(a)
			}
			return raw, nil
		}, "owned")
	}
	a, e := snapshot(base + "\nnetwork \"b\"\nnetwork \"a\"")
	if e != nil {
		t.Fatal(e)
	}
	b, e := snapshot(base + "\nnetwork \"a\"\nnetwork \"b\"")
	if e != nil || a != b {
		t.Fatal(e)
	}
	for _, bad := range []string{"", `{}`, strings.Replace(base, `"readonly":true`, `"readonly":null`, 1), strings.Replace(base, `"memory":1`, `"memory":"secret"`, 1), base + "\nunexpected private data", strings.Repeat("x", 65537)} {
		if _, e = snapshot(bad); e == nil {
			t.Fatal("accepted invalid projection")
		}
	}
	for _, excluded := range []string{".Config.Env", ".Source", ".IPAddress", ".HostPort"} {
		if strings.Contains(InvariantFormat, excluded) {
			t.Fatal("private/dynamic field", excluded)
		}
	}
}
