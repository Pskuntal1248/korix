package main

import (
	"bytes"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnboardPrivateScenarioRoundTripUsesSameAdmission(t *testing.T) {
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Load(filepath.Join(root, "test/multiservice/json-incident-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	p := onboarding.Profile{APIVersion: onboarding.Version, Name: s.Metadata.Name, Compose: s.App.Compose.File, Primary: s.App.Compose.Service, Incident: *s.Incident, Agent: s.Agent, Checks: s.Checks, Preserve: s.Preserve, Config: s.App.Config, Data: s.App.Data, Restart: s.RestartProbe, Limits: s.Limits}
	raw, e := yaml.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	profile := filepath.Join(t.TempDir(), "profile.yaml")
	os.WriteFile(profile, raw, 0600)
	args := []string{"onboard", "--project", root, "--runtime-policy", filepath.Join(root, "test/multiservice/runtime-policy.json")}
	c, out, errw := do(append(args, profile)...)
	if c != 0 || !strings.Contains(out, `"runnable": true`) || !strings.Contains(out, `"executed": false`) || strings.Contains(out, "seed-v1") || strings.Contains(out, "RECORDS_MODE") {
		t.Fatal(c, out, errw)
	}
	c, out, errw = do(append(args, "--scenario", profile)...)
	if c != 0 {
		t.Fatal(c, errw)
	}
	generated, e := scenario.Parse(bytes.NewBufferString(out))
	if e != nil {
		t.Fatal(e)
	}
	if generated.Mode != scenario.ModeIncidentLibrary || generated.App.Config == nil || generated.App.Data == nil {
		t.Fatal("contract lost")
	}
	path := filepath.Join(t.TempDir(), "scenario.yaml")
	os.WriteFile(path, []byte(out), 0600)
	c, out, errw = do("admit", "--project", root, "--runtime-policy", filepath.Join(root, "test/multiservice/runtime-policy.json"), path)
	if c != 0 || !strings.Contains(out, `"runnable": true`) {
		t.Fatal(c, out, errw)
	}
	// Compiler does not make output files or deploy/read keys, even on failure.
	os.WriteFile(profile, []byte("apiVersion: bad\n"), 0600)
	c, out, _ = do(append(args, profile)...)
	if c != 3 || out != "" {
		t.Fatal(c, out)
	}
}
