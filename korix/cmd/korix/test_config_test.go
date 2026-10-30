package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test-only isolation. Production os.UserConfigDir and immutable claims stay intact.
func isolatedUserConfig(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg-config"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(home, config)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		t.Fatal("test config escaped isolated HOME", config, err)
	}
	return config
}

func TestConfigIsolationUsesCurrentPlatformAndUniqueHomes(t *testing.T) {
	first := isolatedUserConfig(t)
	second := isolatedUserConfig(t)
	if first == second {
		t.Fatal("test config roots reused")
	}
	actual, err := os.UserConfigDir()
	if err != nil || actual != second {
		t.Fatal("current platform config not isolated", actual, err)
	}
}
