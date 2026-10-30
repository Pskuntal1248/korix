package dockercli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"text/template"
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

// Docker28 evaluates a Go struct first, then retries the raw API JSON with
// missingkey=error. NanoCpus is the JSON tag, not the Go field NanoCPUs. That
// typo forces fallback, which then fails on omitted optional mount names or
// Tmpfs. Mirror both passes rather than returning a canned projection string.
// Schema/behavior: docker/cli v28.3.2 cli/command/inspect/inspector.go;
// moby/moby v28.3.2 api/types/container/{hostconfig,container}.go.
func TestInvariantDocker28TypedProjection(t *testing.T) {
	type hostConfig struct {
		Memory                       int64
		NanoCPUs                     int64 `json:"NanoCpus"`
		PidsLimit                    *int64
		ReadonlyRootfs, Privileged   bool
		NetworkMode                  string
		CapAdd, CapDrop, SecurityOpt []string
		Tmpfs                        map[string]string `json:",omitempty"`
	}
	type mountPoint struct {
		Type        string `json:",omitempty"`
		Name        string `json:",omitempty"`
		Destination string
		RW          bool
	}
	type container struct {
		Image           string
		HostConfig      hostConfig
		NetworkSettings struct{ Networks map[string]any }
		Mounts          []mountPoint
	}
	for _, kind := range []string{"tmpfs", "volume", "no-mounts"} {
		t.Run(kind, func(t *testing.T) {
			v := container{Image: "sha256:" + strings.Repeat("a", 64), HostConfig: hostConfig{Memory: 268435456, NanoCPUs: 1000000000, ReadonlyRootfs: true, NetworkMode: "korix-owned"}}
			v.NetworkSettings.Networks = map[string]any{"korix-owned": nil}
			if kind != "no-mounts" {
				v.Mounts = []mountPoint{{Type: kind, Destination: "/data", RW: true}}
			}
			if kind == "volume" {
				v.Mounts[0].Name = "korix-owned-data"
			}
			if kind == "tmpfs" {
				v.HostConfig.Tmpfs = map[string]string{"/data": "rw,nosuid,nodev,noexec,size=64m"}
			}
			render := func(format string) (string, bool, error) {
				tm, e := template.New("").Funcs(template.FuncMap{"json": func(v any) string { b, _ := json.Marshal(v); return string(b) }}).Parse(format)
				if e != nil {
					return "", false, e
				}
				var b bytes.Buffer
				if e = tm.Execute(&b, v); e == nil {
					return b.String(), false, nil
				}
				raw, _ := json.Marshal(v)
				var fallback any
				if e = json.Unmarshal(raw, &fallback); e != nil {
					return "", true, e
				}
				b.Reset()
				e = tm.Option("missingkey=error").Execute(&b, fallback)
				return b.String(), true, e
			}
			old := strings.Replace(InvariantFormat, ".HostConfig.NanoCPUs", ".HostConfig.NanoCpus", 1)
			if _, fallback, e := render(old); e == nil || !fallback {
				t.Fatal("old typo did not reproduce Docker28 failure", fallback, e)
			}
			snapshot := func(value container) (string, error) {
				v = value
				return InvariantSnapshot(context.Background(), func(_ context.Context, a ...string) (string, error) {
					if len(a) != 5 || a[3] != InvariantFormat || a[4] != "owned" {
						return "", fmt.Errorf("unexpected inspect")
					}
					out, fallback, e := render(a[3])
					if fallback {
						t.Error("projection unexpectedly used raw fallback")
					}
					return out, e
				}, "owned")
			}
			baseline, e := snapshot(v)
			if e != nil {
				t.Fatal(e)
			}
			v.HostConfig.NanoCPUs /= 2
			changed, e := snapshot(v)
			if e != nil || changed == baseline {
				t.Fatal("CPU drift lost", e)
			}
			if kind == "volume" {
				v.Mounts[0].Name = "korix-owned-other"
				other, e := snapshot(v)
				if e != nil || other == changed {
					t.Fatal("volume identity drift lost", e)
				}
			}
		})
	}
}
