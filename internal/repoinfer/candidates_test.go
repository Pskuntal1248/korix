package repoinfer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const flaskrLikeApp = `from flask import Flask
app = Flask(__name__)

@app.route("/")
def index():
    return "ok"

@app.route("/login", methods=["GET", "POST"])
def login():
    return "login"

@app.route("/post/<int:id>")
def show_post(id):
    return "post"

@app.post("/create")
def create():
    return "created"
`

func TestDeriveCandidatesFlaskRoutes(t *testing.T) {
	dir := writeRepo(t, map[string]string{
		"app.py":           flaskrLikeApp,
		"requirements.txt": "flask\n",
	})
	_, c, err := DeriveCandidates(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Routes) != 4 {
		t.Fatalf("routes: %+v", c.Routes)
	}
	var login RouteCandidate
	for _, r := range c.Routes {
		if r.Path == "/login" {
			login = r
		}
		if !strings.Contains(r.Source, "app.py:") {
			t.Fatalf("route missing file:line evidence: %+v", r)
		}
	}
	if !hasMethod(login.Methods, "POST") || !hasMethod(login.Methods, "GET") {
		t.Fatalf("login methods: %v", login.Methods)
	}
	// Parameterized route excluded from check candidates.
	for _, ch := range c.Checks {
		if strings.Contains(ch.Route, "<") {
			t.Fatalf("parameterized route must not be a check candidate: %+v", ch)
		}
	}
	if len(c.Checks) != 2 { // "/" and "/login"
		t.Fatalf("checks: %+v", c.Checks)
	}
	if c.Workload == nil || len(c.Workload.Routes) != 2 {
		t.Fatalf("workload: %+v", c.Workload)
	}
	if !strings.Contains(c.Workload.Description, "unverified") {
		t.Fatalf("workload must state correspondence is unverified: %s", c.Workload.Description)
	}
	if c.Agent == nil || c.Agent.Runtime != "python" {
		t.Fatalf("agent: %+v", c.Agent)
	}
	// Multiple GET candidates -> confirmation question, not silent choice.
	var q *Question
	for i := range c.Questions {
		if c.Questions[i].ID == "business-check" {
			q = &c.Questions[i]
		}
	}
	if q == nil || q.Blocking || len(q.Options) != 2 {
		t.Fatalf("business-check question: %+v", c.Questions)
	}
	joined := strings.Join(c.Limits, " ")
	if !strings.Contains(joined, "never feed admission directly") {
		t.Fatalf("limits must state candidates never feed admission: %s", joined)
	}
}

func TestDeriveCandidatesExpressAndDjango(t *testing.T) {
	dir := writeRepo(t, map[string]string{
		"server.js":    "const app = require('express')()\napp.get('/health', (req,res)=>res.send('ok'))\napp.post('/items', (req,res)=>res.send('new'))\napp.listen(3000)\n",
		"package.json": "{\"dependencies\":{\"express\":\"*\"}}",
	})
	_, c, err := DeriveCandidates(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Checks) != 1 || c.Checks[0].Route != "/health" {
		t.Fatalf("express checks: %+v", c.Checks)
	}
	if c.Agent == nil || c.Agent.Runtime != "node" {
		t.Fatalf("agent: %+v", c.Agent)
	}

	dir2 := writeRepo(t, map[string]string{
		"mysite/urls.py":   "from django.urls import path\nurlpatterns = [path('polls/', views.index)]\n",
		"manage.py":        "import django\n",
		"requirements.txt": "django\n",
	})
	_, c2, err := DeriveCandidates(context.Background(), dir2)
	if err != nil {
		t.Fatal(err)
	}
	if len(c2.Routes) != 1 || c2.Routes[0].Path != "/polls/" {
		t.Fatalf("django routes: %+v", c2.Routes)
	}
}

func TestDeriveCandidatesNoRoutes(t *testing.T) {
	dir := writeRepo(t, map[string]string{
		"main.go": "package main\nfunc main() {}\n",
		"go.mod":  "module example.com/x\n",
	})
	_, c, err := DeriveCandidates(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Checks) != 0 || c.Workload != nil {
		t.Fatalf("no routes -> no checks/workload: %+v", c)
	}
	if len(c.Questions) != 0 {
		t.Fatalf("no business-check question without candidates: %+v", c.Questions)
	}
}
