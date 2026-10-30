package configfile

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestActualReadOnlyResetConfigRejectsChangedAndExtraVolumeState(t *testing.T) {
	for _, change := range []string{"", "value", "missing-key", "extra-key", "extra-file", "duplicate", "symlink", "hardlink"} {
		t.Run(change, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "app.json")
			values := map[string]string{"MODE": "ok", "FEATURE": "stable"}
			encoded, _ := json.Marshal(values)
			p := Plan{Config: Config{Service: "app", Volume: "config", File: file, Values: values}, Mount: dir, SHA256: fmt.Sprintf("%x", sha256.Sum256(encoded))}
			os.WriteFile(file, encoded, 0600)
			switch change {
			case "value":
				os.WriteFile(file, []byte(`{"MODE":"bad","FEATURE":"stable"}`), 0600)
			case "missing-key":
				os.WriteFile(file, []byte(`{"MODE":"ok"}`), 0600)
			case "extra-key":
				os.WriteFile(file, []byte(`{"MODE":"ok","FEATURE":"stable","EXTRA":"x"}`), 0600)
			case "extra-file":
				os.WriteFile(filepath.Join(dir, "extra"), []byte("x"), 0600)
			case "duplicate":
				os.WriteFile(file, []byte(`{"MODE":"bad","MODE":"ok","FEATURE":"stable"}`), 0600)
			case "symlink":
				os.Remove(file)
				os.Symlink(filepath.Join(t.TempDir(), "outside"), file)
			case "hardlink":
				os.Link(file, filepath.Join(t.TempDir(), "link"))
			}
			before, _ := os.ReadFile(file)
			digest, e := VerifyReset(context.Background(), p, func(c context.Context, args ...string) (string, error) {
				out, e := exec.CommandContext(c, args[0], args[1:]...).Output()
				return string(out), e
			})
			after, _ := os.ReadFile(file)
			if string(before) != string(after) {
				t.Fatal("readback mutated config")
			}
			if change == "" {
				if e != nil || digest != p.SHA256 {
					t.Fatal(digest, e)
				}
			} else if e == nil {
				t.Fatal("changed state accepted")
			}
		})
	}
}
