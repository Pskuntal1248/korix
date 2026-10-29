package dockerbackend

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/checks"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSourceCandidatesPreserveRuntimeAndDoNotEditOriginal(t *testing.T) {
	for _, mode := range []string{"ok", "sink", "wrong-image", "runtime-change", "immutable-edit", "build-fails", "fixture-drift", "extra-input", "extra-during-build", "late-extra-input"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			os.Mkdir(filepath.Join(root, "app"), 0700)
			os.WriteFile(filepath.Join(root, "app/Dockerfile"), []byte("FROM scratch\nCOPY app.py /app.py\n"), 0600)
			os.WriteFile(filepath.Join(root, "app/app.py"), []byte("good"), 0600)
			os.WriteFile(filepath.Join(root, "broken.py"), []byte("bad"), 0600)
			cfg := sourcerepair.Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}
			p, e := sourcerepair.Prepare(filepath.Join(root, "app"), cfg)
			if e != nil {
				t.Fatal(e)
			}
			f := &fake{}
			b, _ := setup(t, f)
			b.ProjectDir = root
			dest := filepath.Join(t.TempDir(), "candidate")
			events := []sourcerepair.Event{}
			failed := false
			b.ConfigureSource(p, dest, func(ev sourcerepair.Event) error {
				if failed && mode == "sink" {
					return errors.New("sink")
				}
				events = append(events, ev)
				return nil
			})
			s := scn("")
			s.App.Build = &scenario.Build{Context: "app", Port: 8080}
			s.App.Source = &cfg
			if e = b.Setup(context.Background(), s); e != nil {
				t.Fatal(e)
			}
			originalExec := b.Exec
			image := "sha256:" + strings.Repeat("b", 64)
			switched := false
			b.Exec = func(c context.Context, a ...string) (string, error) {
				if a[0] == "build" && mode == "extra-during-build" {
					os.WriteFile(filepath.Join(dest, "extra.py"), []byte("unexpected"), 0600)
				}
				if a[0] == "build" && mode == "build-fails" {
					return "", errors.New("build")
				}
				if a[0] == "run" {
					switched = true
				}
				if a[0] == "image" {
					return image, nil
				}
				if a[0] == "container" && a[3] == "{{.Image}}" {
					if mode == "wrong-image" {
						return "sha256:" + strings.Repeat("c", 64), nil
					}
					return image, nil
				}
				out, e := originalExec(c, a...)
				if a[0] == "container" && a[3] == dockercli.InvariantFormat {
					if switched {
						out = strings.Replace(out, "sha256:"+strings.Repeat("a", 64), image, 1)
					}
					if mode == "runtime-change" {
						out = strings.Replace(out, `"memory":268435456`, `"memory":1`, 1)
					}
				}
				return out, e
			}
			if _, e = b.WriteSource(context.Background(), "Dockerfile", "bad"); e == nil {
				t.Fatal("edited build metadata")
			}
			if _, e = b.WriteSource(context.Background(), "app.py", "bad"); e != nil {
				t.Fatal(e)
			}
			if mode == "fixture-drift" {
				b.PinSourceFault(strings.Repeat("a", 64))
				if _, e := b.injectSource(context.Background(), scenario.Fault{ID: "fault", Type: scenario.FaultSourceOverlay, Target: "app", Params: map[string]string{"file": "app.py", "patch": "broken.py"}}); e == nil {
					t.Fatal("drifted replacement accepted")
				}
				return
			}
			failed = true
			if mode == "immutable-edit" {
				os.WriteFile(filepath.Join(dest, "Dockerfile"), []byte("changed"), 0600)
			}
			if mode == "extra-input" {
				os.WriteFile(filepath.Join(dest, "extra.py"), []byte("unexpected"), 0600)
			}
			_, e = b.RebuildApp(context.Background())
			if mode == "late-extra-input" {
				if e != nil {
					t.Fatal(e)
				}
				os.WriteFile(filepath.Join(dest, "extra.py"), []byte("unexpected"), 0600)
				if _, e = b.VerifyRuntimeInvariants(context.Background()); e == nil {
					t.Fatal("late candidate input passed")
				}
				os.Remove(filepath.Join(dest, "extra.py"))
				if _, e = b.VerifyRuntimeInvariants(context.Background()); e == nil {
					t.Fatal("candidate evidence failure not latched")
				}
				return
			}
			if mode == "ok" {
				if e != nil {
					t.Fatal(e)
				}
				v, e := b.VerifyRuntimeInvariants(context.Background())
				if e != nil || !v.Passed {
					t.Fatal(v, e)
				}
				if len(events) < 5 {
					t.Fatal(events)
				}
			} else if e == nil {
				t.Fatal("unverified rebuild accepted", mode)
			}
			raw, _ := os.ReadFile(filepath.Join(root, "app/app.py"))
			if string(raw) != "good" {
				t.Fatal("original edited")
			}
		})
	}
}

func TestPrepareSourceSnapshotIsTheBuildContext(t *testing.T) {
	// Regression: the measured baseline builds from the materialized
	// pristine snapshot, and the snapshot path ConfigureSource receives is
	// absolute (the CLI resolves it against the run dir, NOT the project
	// dir), so the build context can never point inside a non-existent
	// project-relative location.
	root := t.TempDir()
	appDir := filepath.Join(root, "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Dockerfile", "app.py"} {
		if err := os.WriteFile(filepath.Join(appDir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := sourcerepair.Prepare(appDir, sourcerepair.Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}})
	if err != nil {
		t.Fatal(err)
	}
	b := NewOS("run-test-src", root)
	if err := os.MkdirAll(filepath.Join(root, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	candDir := filepath.Join(root, "out", "source-candidate")
	var builds [][]string
	b.Exec = func(_ context.Context, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "build" {
			builds = append(builds, args)
			return "", nil
		}
		if len(args) > 0 && args[0] == "port" {
			return "127.0.0.1:8080", nil
		}
		if len(args) > 0 && (args[0] == "image" || args[0] == "container") {
			return "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", nil
		}
		return "", nil
	}
	b.LogsExec = b.Exec
	if e := b.ConfigureSource(plan, candDir, func(sourcerepair.Event) error { return nil }); e != nil {
		t.Fatal(e)
	}
	s := &scenario.Scenario{
		Mode: scenario.ModeBaseline,
		App: scenario.App{
			Build:  &scenario.Build{Context: "app", Port: 8080},
			Health: scenario.Health{Path: "/"},
			Source: &sourcerepair.Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}},
		},
	}
	// The deterministic contract under test ends at the build call: later
	// stages need a real docker daemon (container inspect/invariants) and are
	// covered by the native live tests. A prepareSource wiring failure
	// surfaces before any build, so it is caught by the assertions below.
	e := b.Setup(context.Background(), s)
	if e != nil && strings.Contains(e.Error(), "source") {
		t.Fatalf("prepareSource chain must stay wired for agentless runs: %v", e)
	}
	if len(builds) != 1 {
		t.Fatalf("expected exactly one image build, got %d", len(builds))
	}
	gotCtx := builds[0][len(builds[0])-1]
	if gotCtx != candDir {
		t.Fatalf("build context must be the absolute materialized snapshot %q, got %q", candDir, gotCtx)
	}
	for _, f := range []string{"Dockerfile", "app.py"} {
		if _, e := os.Stat(filepath.Join(candDir, f)); e != nil {
			t.Fatalf("snapshot must contain declared input %q: %v", f, e)
		}
	}
}

func TestWaitHealthyReportsContainerStateAndLogsOnTimeout(t *testing.T) {
	b := NewOS("run-test-hlth", t.TempDir())
	b.name = "korix-app-run-test-hlth"
	b.setEnv(&checks.Env{BaseURL: "http://127.0.0.1:1", Poll: time.Millisecond})
	exec := func(ctx context.Context, args ...string) (string, error) {
		if err := ctx.Err(); err != nil {
			// The diagnostics must not reuse the expired health-window
			// context; a real docker client fails instantly with one.
			return "", fmt.Errorf("diagnostic exec ran with an expired context: %w", err)
		}
		if len(args) > 0 && args[0] == "logs" {
			return "sqlite3.OperationalError: unable to open database file", nil
		}
		if len(args) > 0 && args[0] == "inspect" {
			return `[{"State":{"Running":false,"ExitCode":1,"Status":"exited"}}]`, nil
		}
		return "", nil
	}
	b.Exec = exec
	b.LogsExec = exec
	s := &scenario.Scenario{App: scenario.App{Health: scenario.Health{Path: "/", Within: scenario.Duration{Duration: 50 * time.Millisecond}}}}
	err := b.WaitHealthy(context.Background(), s)
	if err == nil {
		t.Fatal("an unreachable health endpoint must fail")
	}
	msg := err.Error()
	if !strings.Contains(msg, `status "exited" exit 1`) || !strings.Contains(msg, "sqlite3.OperationalError") {
		t.Fatalf("health failure must carry container state and captured logs, got %v", err)
	}
}
