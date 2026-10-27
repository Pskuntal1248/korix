package scenario

import (
	"strings"
	"testing"
)

func TestWritablePathsValidation(t *testing.T) {
	ok := [][]string{{"/var/cache/nginx", "/var/run"}, {"/tmp"}, {"/data/a", "/data/b"}}
	for _, w := range ok {
		s := parse(t, base)
		s.App.WritablePaths = w
		if err := s.Validate(); err != nil {
			t.Errorf("%v should be valid: %v", w, err)
		}
	}
	bad := []struct {
		name string
		w    []string
		want string
	}{
		{"relative", []string{"tmp"}, "absolute"},
		{"root", []string{"/"}, "absolute"},
		{"dotdot", []string{"/a/../b"}, "absolute"},
		{"unclean", []string{"/a//b"}, "absolute"},
		{"trailing slash", []string{"/a/"}, "absolute"},
		{"proc", []string{"/proc/x"}, "/proc"},
		{"sys", []string{"/sys"}, "/proc"},
		{"dev", []string{"/dev"}, "/proc"},
		{"option injection", []string{"/a:rw,exec"}, "absolute"},
		{"space", []string{"/a b"}, "absolute"},
		{"same twice", []string{"/a", "/a"}, "overlaps"},
		{"nested", []string{"/a", "/a/b"}, "overlaps"},
		{"nested reverse", []string{"/a/b", "/a"}, "overlaps"},
		{"run alias", []string{"/run", "/var/run"}, "overlaps"},
		{"run alias child", []string{"/var/run/x", "/run"}, "overlaps"},
		{"too many", []string{"/1", "/2", "/3", "/4", "/5", "/6", "/7", "/8", "/9"}, "at most"},
	}
	for _, c := range bad {
		s := parse(t, base)
		s.App.WritablePaths = c.w
		err := s.Validate()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want error containing %q, got %v", c.name, c.want, err)
		}
	}
}

func TestWritablePathsNeedImageOrBuild(t *testing.T) {
	s := parse(t, base)
	s.App.Build = nil
	s.App.Compose = &Compose{File: "c.yml", Service: "web", Port: 80}
	s.App.WritablePaths = []string{"/tmp"}
	err := s.Validate()
	if err == nil || !strings.Contains(err.Error(), "only valid with image or build") {
		t.Fatalf("got %v", err)
	}
}

func TestVisibleEnvValidation(t *testing.T) {
	for _, c := range []struct {
		name string
		v    []string
		want string
	}{{"secret-looking", []string{"API_KEY"}, "credential"}, {"reserved", []string{"KORIX_A"}, "reserved"}, {"bad name", []string{"a-b"}, "environment variable name"}} {
		s := parse(t, base)
		s.Agent.VisibleEnv = c.v
		if err := s.Validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
	s := parse(t, base)
	s.Agent.VisibleEnv = []string{"APP_MODE", "DB_HOST"}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestAgentBuildContextMustNotBeTheProjectRoot(t *testing.T) {
	for _, ctx := range []string{".", "./", "a/.."} {
		s := parse(t, base)
		s.Agent.Runtime, s.Agent.Entrypoint = "command", "python a.py"
		s.Agent.Build = &AgentBuild{Context: ctx}
		if err := s.Validate(); err == nil || !strings.Contains(err.Error(), "subdirectory") {
			t.Errorf("%q: got %v", ctx, err)
		}
	}
	s := parse(t, base)
	s.Agent.Runtime, s.Agent.Entrypoint = "command", "python a.py"
	s.Agent.Build = &AgentBuild{Context: "agent"}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}
