package dockerbackend

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strings"
	"testing"
)

func TestRuntimeProjectionIndependentOfEnvAndDetectsChanges(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	if e := b.Setup(context.Background(), scn("app:latest")); e != nil {
		t.Fatal(e)
	}
	if _, e := b.SetEnv(context.Background(), "MODE", "fixed"); e != nil {
		t.Fatal(e)
	}
	v, e := b.VerifyRuntimeInvariants(context.Background())
	if e != nil || !v.Passed {
		t.Fatal(v, e)
	}
	original := b.Exec
	b.Exec = func(c context.Context, a ...string) (string, error) {
		out, e := original(c, a...)
		if len(a) > 3 && a[3] == dockercli.InvariantFormat {
			out = strings.Replace(out, `"memory":268435456`, `"memory":536870912`, 1)
		}
		return out, e
	}
	v, e = b.VerifyRuntimeInvariants(context.Background())
	if e != nil || v.Passed || !v.Checked {
		t.Fatal(v, e)
	}
}
