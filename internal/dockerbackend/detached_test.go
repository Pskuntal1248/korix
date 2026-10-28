package dockerbackend

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strings"
	"testing"
)

func TestDetachedExceptionLeavesOtherInvariantsStrict(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if e := b.Setup(context.Background(), scn("app:latest")); e != nil {
		t.Fatal(e)
	}
	b.NetworkOverride = "selected"
	b.invariantBaseline += "\nnetwork \"selected\""
	original := b.Exec
	for _, mode := range []string{"detached", "still-attached", "memory-changed", "extra-network"} {
		b.Exec = func(c context.Context, a ...string) (string, error) {
			o, e := original(c, a...)
			if len(a) > 3 && a[3] == dockercli.InvariantFormat {
				if mode == "still-attached" {
					o += "\nnetwork \"selected\""
				}
				if mode == "memory-changed" {
					o = strings.Replace(o, `"memory":268435456`, `"memory":536870912`, 1)
				}
				if mode == "extra-network" {
					o += "\nnetwork \"extra\""
				}
			}
			return o, e
		}
		v, e := b.VerifyDetachedInvariant(context.Background(), "selected")
		if mode == "detached" && (e != nil || !v.Passed) {
			t.Fatal(v, e)
		}
		if mode != "detached" && e == nil && v.Passed {
			t.Fatal(mode, "false pass")
		}
	}
	if _, e := b.VerifyDetachedInvariant(context.Background(), "arbitrary"); e == nil {
		t.Fatal("arbitrary exemption")
	}
}

func TestCPUFaultExceptionChangesOnlyQuota(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if e := b.Setup(context.Background(), scn("app:latest")); e != nil {
		t.Fatal(e)
	}
	original := b.Exec
	for _, bad := range []bool{false, true} {
		b.Exec = func(c context.Context, a ...string) (string, error) {
			o, e := original(c, a...)
			if len(a) > 3 && a[3] == dockercli.InvariantFormat {
				o = strings.Replace(o, `"nano_cpus":0`, `"nano_cpus":50000000`, 1)
				if bad {
					o = strings.Replace(o, `"memory":268435456`, `"memory":536870912`, 1)
				}
			}
			return o, e
		}
		v, e := b.VerifyCPUFaultInvariant(context.Background(), 50000000)
		if e != nil || v.Passed == bad {
			t.Fatal(v, e, bad)
		}
	}
}
