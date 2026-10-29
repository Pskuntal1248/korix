package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Pskuntal1248/korix/internal/onboarding"
	"go.yaml.in/yaml/v3"
)

func TestInferCmdFlaskAndBlocking(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "app")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"requirements.txt": "Flask==3.1.2\n",
		".python-version":  "3.12\n",
		"app.py":           "from flask import Flask\napp = Flask(__name__)\n",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(sub, n), []byte(c), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errw bytes.Buffer
	if code := inferCmd([]string{sub}, &out, &errw); code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	var proposal struct {
		Stack string `json:"stack"`
		Ready bool   `json:"ready"`
	}
	if err := json.Unmarshal(out.Bytes(), &proposal); err != nil {
		t.Fatal(err)
	}
	if proposal.Stack != "python-flask" || !proposal.Ready {
		t.Fatalf("%+v", proposal)
	}

	empty := filepath.Join(dir, "empty")
	if err := os.MkdirAll(empty, 0755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := inferCmd([]string{empty}, &out, &errw); code != 3 {
		t.Fatalf("exit %d for unknown stack", code)
	}
	if !strings.Contains(out.String(), `"ready": false`) {
		t.Fatal("expected unready proposal with questions")
	}
}

// The CLI emit route must produce the same app-facing profile the library
// join guarantees, and must refuse unresolved blocking questions.
func TestInferEmitProfileCLI(t *testing.T) {
	root := filepath.Join("..", "..", "test", "flaskr-model")
	app := filepath.Join(root, "app")
	var out, errw bytes.Buffer
	code := inferCmd([]string{"--emit-profile", "--name", "flaskr-controlled-ordering-repair", "--context", "app", "--port", "8080", "--readiness-path", "/", "--editable", "flaskr/blog.py", app}, &out, &errw)
	if code != 0 {
		t.Fatalf("emit exit %d: %s", code, errw.String())
	}
	var prof onboarding.Profile
	if e := yaml.Unmarshal(out.Bytes(), &prof); e != nil {
		t.Fatalf("emitted profile must parse: %v", e)
	}
	hand, e := onboarding.Load(filepath.Join(root, "profile.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	// The flag-only emit path cannot declare writable paths; those come from
	// the answers profile. Compare the remaining app setup.
	hand.Single.WritablePaths = nil
	if !reflect.DeepEqual(prof.Single, hand.Single) {
		t.Fatalf("emitted app setup differs from reviewed fixture:\ngot  %+v\nwant %+v", prof.Single, hand.Single)
	}
	if prof.Incident.ID != "" || prof.Agent != nil || len(prof.Checks) != 0 {
		t.Fatal("emit must not author experiment sections")
	}
	if _, e = onboarding.Compile(prof, root, ""); e == nil {
		t.Fatal("profile without experiment sections must not compile")
	}
	var out2, errw2 bytes.Buffer
	if code = inferCmd([]string{"--emit-profile", "--name", "x", "--context", "app", app}, &out2, &errw2); code == 0 {
		t.Fatal("unresolved port question must refuse emission")
	}
}
