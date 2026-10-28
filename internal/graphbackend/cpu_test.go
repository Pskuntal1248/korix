package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"strconv"
	"strings"
	"testing"
)

func TestCPUQuotaOwnershipReductionAndConfirmation(t *testing.T) {
	for _, mode := range []string{"ok", "noop", "unknown", "wrong-owner", "failed"} {
		t.Run(mode, func(t *testing.T) {
			b := NewOS("run-cpu-test", "unused", pol())
			b.primary = &dockerbackend.Backend{}
			b.services = map[string]*dockerbackend.Backend{"api": b.primary, "db": {}}
			b.isolated = map[string]bool{}
			b.cpuFault = map[string]int64{}
			b.originalCPU = map[string]int64{"db": 1000000000}
			n := int64(1000000000)
			writes := 0
			b.Exec = func(c context.Context, a ...string) (string, error) {
				if a[0] == "update" {
					writes++
					if mode == "failed" {
						return "", errors.New("unknown")
					}
					if mode != "noop" {
						f, _ := strconv.ParseFloat(a[2], 64)
						n = int64(f * 1e9)
					}
					return "", nil
				}
				if a[0] == "container" && strings.Contains(a[3], "NanoCpus") {
					if mode == "unknown" {
						return "garbage", nil
					}
					return strconv.FormatInt(n, 10), nil
				}
				if mode == "wrong-owner" {
					return `{}`, nil
				}
				return `{"korix.run":"run-cpu-test","korix.managed":"true"}`, nil
			}
			c := context.Background()
			if _, e := b.RestoreServiceCPU(c, "db"); e == nil || writes != 0 {
				t.Fatal("restore without confirmed fault")
			}
			for _, target := range []string{"api", "missing"} {
				if _, e := b.injectCPU(c, scenario.Fault{Target: target, Params: map[string]string{"cpu": "0.05"}}); e == nil {
					t.Fatal("target escaped")
				}
			}
			v, e := b.injectCPU(c, scenario.Fault{Target: "db", Params: map[string]string{"cpu": "0.05"}})
			if mode == "ok" {
				if e != nil || !v.Applied || n != 50000000 {
					t.Fatal(v, e, n)
				}
				if _, e = b.RestoreServiceCPU(c, "db"); e != nil || n != 1000000000 {
					t.Fatal(e, n)
				}
			} else if v.Applied || b.cpuFault["db"] != 0 {
				t.Fatal("false confirmation", v, e)
			}
		})
	}
}
