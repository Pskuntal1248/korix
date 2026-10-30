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
	"time"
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

func TestSingleOnboardSummaryPrivateEmissionAndAdmission(t *testing.T) {
	for _, build := range []bool{false, true} {
		root := t.TempDir()
		os.Mkdir(filepath.Join(root, "agent"), 0700)
		os.Mkdir(filepath.Join(root, "web"), 0700)
		os.WriteFile(filepath.Join(root, "web/Dockerfile"), []byte("FROM scratch\n"), 0600)
		single := &onboarding.Single{Image: "private-owned-image:test", Port: 8080, Health: scenario.Health{Path: "/ready"}}
		if build {
			single.Image = ""
			single.Port = 0
			single.Build = &scenario.Build{Context: "web", Port: 8080}
		}
		p := onboarding.Profile{APIVersion: onboarding.Version, Name: "owned-single", Single: single, Incident: scenario.Incident{ID: "service-process-crash", Version: "1", Target: "app", ExpectedCheck: "operation"}, Agent: &scenario.Agent{Runtime: "command", Build: &scenario.AgentBuild{Context: "agent"}, Entrypoint: "python /agent.py", Task: "private owner task", Tools: []string{"http_get", "restart_app", "submit"}}, Checks: []scenario.Check{{ID: "operation", Type: scenario.CheckHTTP, Path: "/operation", Body: "private owner assertion"}, {ID: "unrelated", Type: scenario.CheckHTTP, Path: "/unrelated"}}, Preserve: []string{"unrelated"}}
		p.Limits = scenario.Limits{Setup: scenario.Duration{Duration: time.Second}, Grade: scenario.Duration{Duration: time.Second}, Agent: scenario.Duration{Duration: time.Second}}
		raw, _ := yaml.Marshal(p)
		profile := filepath.Join(root, "owned.yaml")
		os.WriteFile(profile, raw, 0600)
		c, out, errw := do("onboard", "--project", root, profile)
		if c != 0 || !strings.Contains(out, `"runtime": "docker-single"`) || !strings.Contains(out, `"primary": "app"`) || strings.Contains(out, "private owner") || strings.Contains(out, "private-owned-image") {
			t.Fatal(c, out, errw)
		}
		c, out, errw = do("onboard", "--project", root, "--scenario", profile)
		if c != 0 {
			t.Fatal(c, errw)
		}
		generated, e := scenario.Parse(strings.NewReader(out))
		if e != nil || generated.App.Compose != nil || len(generated.Preserve) != 1 {
			t.Fatal(generated, e)
		}
		path := filepath.Join(root, "generated.yaml")
		os.WriteFile(path, []byte(out), 0600)
		if c, out, errw = do("admit", "--project", root, path); c != 0 || !strings.Contains(out, `"runnable": true`) {
			t.Fatal(c, out, errw)
		}
	}
}
