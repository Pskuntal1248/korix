package main

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFlaskrProfileAdmissionNoModelEffects(t *testing.T) {
	root := filepath.Join("..", "..", "test", "flaskr-model")
	p, e := onboarding.Load(filepath.Join(root, "profile.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	c, e := onboarding.Compile(p, root, "")
	if e != nil {
		t.Fatal(e)
	}
	if !c.Admission.Runnable || p.Agent.LLM != nil || p.Single.Source == nil || len(p.Single.Source.Editable) != 1 || p.Single.Source.Editable[0] != "flaskr/blog.py" {
		t.Fatal("unexpected fixture policy")
	}
	for _, f := range p.Single.Source.Inputs {
		if strings.Contains(f, "fixture") || strings.Contains(f, "check") || strings.Contains(f, ".env") {
			t.Fatal("private check/fixture selected as app input")
		}
	}
	healthy, e := os.ReadFile(filepath.Join(root, "app", "flaskr", "blog.py"))
	if e != nil {
		t.Fatal(e)
	}
	broken, e := os.ReadFile(filepath.Join(root, "fixtures", "broken-blog.py"))
	if e != nil {
		t.Fatal(e)
	}
	if string(broken) != strings.Replace(string(healthy), "ORDER BY created DESC", "ORDER BY created ASC", 1) {
		t.Fatal("fixture has changes beyond controlled ordering bug")
	}
	digest, e := modelProfileSHA(p)
	if e != nil {
		t.Fatal(e)
	}
	a, _, _ := approvalFixture(t)
	a.ProfileSHA256 = digest
	a.ExpiresAt = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if e = a.match(a.ProjectID, p, time.Now()); e != nil {
		t.Fatal(e)
	}
	a.apply(&p)
	if _, e = onboarding.Compile(p, root, ""); e != nil {
		t.Fatal("effective operator model profile not admitted", e)
	}
}

func TestFlaskrGrantConfigRefusesKeyInProjectAndDuplicateID(t *testing.T) {
	root, e := filepath.Abs(filepath.Join("..", "..", "test", "flaskr-model"))
	if e != nil {
		t.Fatal(e)
	}
	p, e := onboarding.Load(filepath.Join(root, "profile.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	a, _, _ := approvalFixture(t)
	a.ProfileSHA256, _ = modelProfileSHA(p)
	a.ExpiresAt = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	a.EnvFile = filepath.Join(root, "missing.env")
	configPath := filepath.Join(t.TempDir(), "server.json")
	write := func(c serverConfig) {
		b, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(configPath, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	c := serverConfig{Projects: []serverProject{{ID: "flaskr", Project: root, ModelApproval: &a}}}
	write(c)
	if _, e = loadServerConfig(configPath); e == nil {
		t.Fatal("credential in project tree accepted")
	}
	a.EnvFile = filepath.Join(t.TempDir(), "missing.env")
	write(c)
	if _, e = loadServerConfig(configPath); e != nil {
		t.Fatal("config should not read absent key", e)
	}
	b := a
	b.ProjectID = "flaskr-other"
	c.Projects = append(c.Projects, serverProject{ID: "flaskr-other", Project: root, ModelApproval: &b})
	write(c)
	if _, e = loadServerConfig(configPath); e == nil {
		t.Fatal("duplicate allowance identity accepted")
	}
}
