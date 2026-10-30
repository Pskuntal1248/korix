package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"go.yaml.in/yaml/v3"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Production registration/reload/start provenance for a fixed graph source
// target. Does not claim graph execution, Docker, models or completed lifecycle.
func TestGraphSourceAPIRegistrationReopenAndStaleStart(t *testing.T) {
	for _, changed := range []string{"replacement", "selected-source", "symlinked-project"} {
		t.Run(changed, func(t *testing.T) {
			repo, e := filepath.Abs("../..")
			if e != nil {
				t.Fatal(e)
			}
			root := t.TempDir()
			for _, p := range []string{"test/multiservice/cpu-quota-compose.yaml", "test/multiservice/cpu-quota-scenario.yaml", "test/multiservice/tcp-api/Dockerfile", "test/multiservice/tcp-api/app.py", "test/multiservice/tcp-db/Dockerfile", "test/multiservice/tcp-db/app.py", "test/multiservice/seed.json", "test/multiservice/runtime-policy.json", "test/agent-llm/agent/Dockerfile"} {
				b, e := os.ReadFile(filepath.Join(repo, p))
				if e != nil {
					t.Fatal(e)
				}
				q := filepath.Join(root, p)
				if e = os.MkdirAll(filepath.Dir(q), 0700); e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(q, b, 0600); e != nil {
					t.Fatal(e)
				}
			}
			sc, e := scenario.Load(filepath.Join(root, "test/multiservice/cpu-quota-scenario.yaml"))
			if e != nil {
				t.Fatal(e)
			}
			sc.Agent.LLM = nil
			sc.Agent.Tools = []string{"http_get", "read_source", "write_source", "rebuild_app", "submit"}
			sc.Agent.Task = "Investigate failed operation, repair and submit."
			replacement := filepath.Join(root, "replacement.py")
			if e = os.WriteFile(replacement, []byte("broken"), 0600); e != nil {
				t.Fatal(e)
			}
			p := onboarding.Profile{APIVersion: onboarding.Version, Name: "graph-source-api", Compose: sc.App.Compose.File, Primary: sc.App.Compose.Service, Source: &sourcerepair.Config{Service: "db", Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}, Incident: scenario.Incident{ID: "source-behavior-regression", Version: "2", Target: "db", Key: "app.py", Value: "replacement.py", ExpectedCheck: "up"}, Agent: sc.Agent, Checks: sc.Checks, Preserve: sc.Preserve, Data: sc.App.Data, Restart: []string{"db"}, Limits: sc.Limits}
			raw, e := yaml.Marshal(p)
			if e != nil {
				t.Fatal(e)
			}
			history := t.TempDir()
			st, e := runstore.Open(history)
			if e != nil {
				t.Fatal(e)
			}
			defer st.Close()
			svc, e := execution.New(st)
			if e != nil {
				t.Fatal(e)
			}
			projectRoot := root
			if changed == "symlinked-project" {
				projectRoot = filepath.Join(t.TempDir(), "project")
				if e := os.Symlink(root, projectRoot); e != nil {
					t.Fatal(e)
				}
			}
			project := serverProject{ID: "owned", Name: "Owned", Project: projectRoot, Policy: filepath.Join(root, "test/multiservice/runtime-policy.json")}
			makeAPI := func() *localapi.Server {
				a := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
				if e := configureOnboarding(a, []serverProject{project}, history); e != nil {
					t.Fatal(e)
				}
				return a
			}
			api := makeAPI()
			body, _ := json.Marshal(localapi.OnboardRequest{ProjectID: "owned", ProfileYAML: string(raw)})
			req := httptest.NewRequest("POST", "http://127.0.0.1:8080/v1/onboarding", strings.NewReader(string(body)))
			req.Header.Set("Authorization", "Bearer test")
			w := httptest.NewRecorder()
			api.ServeHTTP(w, req)
			if w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			var reg localapi.Registration
			if e = json.Unmarshal(w.Body.Bytes(), &reg); e != nil {
				t.Fatal(e)
			}
			if makeAPI().Execute[reg.Experiment.ID] == nil {
				t.Fatal("unchanged graph registration lost")
			}
			target := replacement
			if changed == "selected-source" {
				target = filepath.Join(root, "test/multiservice/tcp-db/app.py")
			}
			if e = os.WriteFile(target, []byte("changed admitted input"), 0600); e != nil {
				t.Fatal(e)
			}
			if makeAPI().Execute[reg.Experiment.ID] != nil {
				t.Fatal("changed source fixture restored")
			}
			if _, e = api.Execute[reg.Experiment.ID](context.Background(), "run-graph-stale", t.TempDir(), func(string, any) error { return nil }); e == nil {
				t.Fatal("stale graph source start accepted")
			}
		})
	}
}
