package dockercli

import (
	"context"
	"encoding/json"
	"testing"
)

func TestResetNetworkPolicyReadbackNormalizesOnlyFreshLabels(t *testing.T) {
	v := map[string]any{"labels": Labels("run-12345678", "network"), "driver": "bridge", "scope": "local", "internal": true, "attachable": false, "ingress": false, "ipv6": false, "options": map[string]string{}, "ipam_driver": "default", "ipam_options": nil}
	run := "run-12345678"
	read := func() (string, error) {
		raw, _ := json.Marshal(v)
		return ResetNetworkDigest(context.Background(), func(_ context.Context, args ...string) (string, error) {
			if len(args) != 5 || args[3] != ResetNetworkFormat || args[4] != "korix-net-"+run {
				t.Fatal(args)
			}
			return string(raw), nil
		}, "korix-net-"+run, run)
	}
	baseline, e := read()
	if e != nil {
		t.Fatal(e)
	}
	run = "next-12345678"
	v["labels"] = Labels(run, "network")
	next, e := read()
	if e != nil || baseline != next {
		t.Fatal("fresh labels changed policy identity", e)
	}
	for _, change := range []struct {
		key   string
		value any
	}{{"internal", false}, {"attachable", true}, {"ipv6", true}, {"options", map[string]string{"com.docker.network.bridge.enable_icc": "false"}}} {
		old := v[change.key]
		v[change.key] = change.value
		changed, e := read()
		if e != nil || changed == baseline {
			t.Fatal("network policy drift lost", change.key, e)
		}
		v[change.key] = old
	}
	v["labels"] = Labels("other-12345678", "network")
	if _, e = read(); e == nil {
		t.Fatal("unowned network accepted")
	}
	v["labels"] = Labels(run, "network")
	delete(v, "internal")
	if _, e = read(); e == nil {
		t.Fatal("missing policy accepted")
	}
}
