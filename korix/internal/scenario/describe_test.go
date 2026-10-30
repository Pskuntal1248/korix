package scenario

import (
	"strings"
	"testing"
)

func TestDescribeShowsEffectiveProcessKillSettings(t *testing.T) {
	cases := []struct {
		f    Fault
		want []string
	}{
		{Fault{ID: "a", Type: FaultProcessKill, Target: "app"}, []string{"mode=crash (default)"}},
		{Fault{ID: "a", Type: FaultProcessKill, Target: "app", Params: map[string]string{"mode": "crash"}}, []string{"mode=crash"}},
		{Fault{ID: "a", Type: FaultProcessKill, Target: "app", Params: map[string]string{"mode": "graceful"}}, []string{"mode=graceful", "grace=10s (default)", "stop signal from the image"}},
		{Fault{ID: "a", Type: FaultProcessKill, Target: "app", Params: map[string]string{"mode": "graceful", "grace": "30s"}}, []string{"grace=30s"}},
	}
	for _, c := range cases {
		got := c.f.Describe()
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%q missing %q", got, w)
			}
		}
	}
	if explicit := (Fault{ID: "a", Type: FaultProcessKill, Target: "app", Params: map[string]string{"mode": "crash"}}).Describe(); strings.Contains(explicit, "default") {
		t.Errorf("explicit mode must not be labeled default: %s", explicit)
	}
}
