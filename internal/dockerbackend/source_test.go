package dockerbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
