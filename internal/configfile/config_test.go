package configfile

import (
	"context"
	"github.com/Pskuntal1248/korix/internal/application"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestActualJSONFileSeedEditPreservesUnrelatedKey(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.json")
	p := Plan{Config: Config{Service: "db", Volume: "config", File: file, Values: map[string]string{"MODE": "ok", "FEATURE": "stable"}}, Mount: dir}
	run := func(c context.Context, a ...string) (string, error) {
		out, e := exec.CommandContext(c, a[0], a[1:]...).Output()
		return string(out), e
	}
	c := context.Background()
	v, e := Run(c, p, "seed", "", "", run)
	if e != nil || v["MODE"] != "ok" {
		t.Fatal(v, e)
	}
	if _, e = Run(c, p, "seed", "", "", run); e == nil {
		t.Fatal("overwrite seed")
	}
	v, e = Run(c, p, "set", "MODE", "broken", run)
	if e != nil || v["MODE"] != "broken" || v["FEATURE"] != "stable" {
		t.Fatal(v, e)
	}
	if _, e = Run(c, p, "set", "OTHER", "x", run); e == nil {
		t.Fatal("undeclared key")
	}
	os.Remove(file)
	os.Symlink(filepath.Join(dir, "other"), file)
	if _, e = Run(c, p, "set", "MODE", "ok", run); e == nil {
		t.Fatal("symlink followed")
	}
}
func TestJSONConfigAdmissionSeparateContainedVolume(t *testing.T) {
	g := application.ComposePlan{Mounts: map[string][]application.Mount{"db": {{Volume: "config", Target: "/config"}}}}
	for _, c := range []Config{{Service: "db", Volume: "config", File: "/config/app.json", Values: map[string]string{"MODE": "ok"}}, {Service: "db", Volume: "config", File: "/outside/x", Values: map[string]string{"MODE": "ok"}}, {Service: "db", Volume: "config", File: "/config/app.json", Values: map[string]string{"PASSWORD": "x"}}} {
		p, e := Prepare(c, g)
		if c.File == "/config/app.json" && c.Values["MODE"] != "" {
			if e != nil || p.Mount != "/config" {
				t.Fatal(p, e)
			}
		} else if e == nil {
			t.Fatal(c)
		}
	}
}
func TestMalformedConfigAndUnknownHelperStateRefused(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.json")
	p := Plan{Config: Config{File: file, Values: map[string]string{"MODE": "ok"}}}
	run := func(c context.Context, a ...string) (string, error) {
		out, e := exec.CommandContext(c, a[0], a[1:]...).Output()
		return string(out), e
	}
	for _, raw := range []string{`{"MODE":"ok","MODE":"bad"}`, `{"MODE":false}`, `{"MODE":"ok","EXTRA":"x"}`, `[]`} {
		os.WriteFile(file, []byte(raw), 0600)
		if _, e := Run(context.Background(), p, "read", "", "", run); e == nil {
			t.Fatal(raw)
		}
	}
}

func TestHelperConfirmationRejectsWrongValueExtraAndUnchangedSeed(t *testing.T) {
	p := Plan{Config: Config{Values: map[string]string{"MODE": "ok"}}}
	for _, out := range []string{`{"values":{"MODE":"wrong"}}`, `{"values":{"MODE":"ok"}} {}`, `{"values":{"OTHER":"ok"}}`} {
		_, e := Run(context.Background(), p, "seed", "", "", func(context.Context, ...string) (string, error) { return out, nil })
		if e == nil {
			t.Fatal(out)
		}
	}
}

func TestActualMissingConfigKeyRestoredWithoutChangingOtherKeys(t *testing.T) {
	dir := t.TempDir()
	p := Plan{Config: Config{File: filepath.Join(dir, "app.json"), Values: map[string]string{"MODE": "ok", "FEATURE": "stable"}}}
	run := func(c context.Context, a ...string) (string, error) {
		out, e := exec.CommandContext(c, a[0], a[1:]...).Output()
		return string(out), e
	}
	c := context.Background()
	if _, e := Run(c, p, "seed", "", "", run); e != nil {
		t.Fatal(e)
	}
	v, e := Run(c, p, "remove", "MODE", "", run)
	if e != nil || len(v) != 1 || v["FEATURE"] != "stable" {
		t.Fatal(v, e)
	}
	if _, e := Run(c, p, "remove", "MODE", "", run); e == nil {
		t.Fatal("already missing counted as applied")
	}
	v, e = Run(c, p, "set", "MODE", "ok", run)
	if e != nil || v["MODE"] != "ok" || v["FEATURE"] != "stable" {
		t.Fatal(v, e)
	}
}
