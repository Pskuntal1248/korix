package sourceprep

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func source(t *testing.T) (string, Spec) {
	t.Helper()
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "agent"), 0700)
	os.WriteFile(filepath.Join(root, "server.py"), []byte("print('owned')\n"), 0600)
	os.WriteFile(filepath.Join(root, "requirements.txt"), []byte(""), 0600)
	os.WriteFile(filepath.Join(root, "agent/Dockerfile"), []byte("FROM python:3.12-slim\n"), 0600)
	os.WriteFile(filepath.Join(root, "agent/agent.py"), []byte("print('agent')\n"), 0600)
	return root, Spec{BaseImage: "python:3.12-slim", Files: []string{"requirements.txt", "server.py"}, Install: [][]string{{"python", "-m", "pip", "install", "-r", "requirements.txt"}}, Command: []string{"python", "server.py"}, Port: 8080, AgentContext: "agent", AgentFiles: []string{"agent/Dockerfile", "agent/agent.py"}}
}
func TestExplicitSourcePlanSnapshotAndChangedBytes(t *testing.T) {
	root, s := source(t)
	p, e := Prepare(context.Background(), root, s)
	if e != nil || p.Executed || p.Digest == "" || strings.Contains(p.Dockerfile, "COPY .") || !strings.Contains(p.Dockerfile, `CMD ["python","server.py"]`) {
		t.Fatal(p, e)
	}
	out := filepath.Join(t.TempDir(), "snapshot")
	if e = Materialize(context.Background(), root, out, p); e != nil {
		t.Fatal(e)
	}
	if e = VerifySnapshot(out, p); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(out, "agent/agent.py")); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(root, "server.py"), []byte("changed"), 0600)
	if e = Materialize(context.Background(), root, filepath.Join(t.TempDir(), "changed"), p); e == nil {
		t.Fatal("changed source accepted")
	}
	os.WriteFile(filepath.Join(out, "app/server.py"), []byte("changed"), 0600)
	if e = VerifySnapshot(out, p); e == nil {
		t.Fatal("changed snapshot accepted")
	}
}
func TestSourcePlanRejectsUnsafeOrImplicitInputs(t *testing.T) {
	for _, mode := range []string{"secret", "escape", "glob", "symlink", "missing-agent", "empty-command", "shell-interpolation", "invalid-image", "duplicate", "output"} {
		t.Run(mode, func(t *testing.T) {
			root, s := source(t)
			switch mode {
			case "secret":
				os.WriteFile(filepath.Join(root, "root.env"), []byte("DO_NOT_READ"), 0600)
				s.Files = []string{"root.env"}
			case "escape":
				s.Files = []string{"../outside"}
			case "glob":
				s.Files = []string{"*.py"}
			case "symlink":
				os.Symlink(filepath.Join(root, "server.py"), filepath.Join(root, "link.py"))
				s.Files = []string{"link.py"}
			case "missing-agent":
				s.AgentFiles = []string{"agent/agent.py"}
			case "empty-command":
				s.Command = nil
			case "shell-interpolation":
				s.Install = [][]string{{"sh", "-c", "echo $SECRET"}}
			case "invalid-image":
				s.BaseImage = "python:3.12\nRUN bad"
			case "duplicate":
				s.Files = append(s.Files, "server.py")
			case "output":
				s.Files = []string{"korix-results/result.json"}
			}
			if _, e := Prepare(context.Background(), root, s); e == nil {
				t.Fatal("unsafe source accepted")
			}
		})
	}
}

func TestFixtureInputsPinnedButNeverCopiedIntoAppBuild(t *testing.T) {
	root, s := source(t)
	os.WriteFile(filepath.Join(root, "broken.py"), []byte("broken fixture"), 0600)
	s.FixtureFiles = []string{"broken.py"}
	p, e := Prepare(context.Background(), root, s)
	if e != nil || strings.Contains(p.Dockerfile, "broken.py") {
		t.Fatal(p, e)
	}
	out := filepath.Join(t.TempDir(), "snapshot")
	if e = Materialize(context.Background(), root, out, p); e != nil {
		t.Fatal(e)
	}
	if e = VerifySnapshot(out, p); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(out, "app/broken.py")); !os.IsNotExist(e) {
		t.Fatal("hidden fixture leaked into app context")
	}
	if _, e = os.Stat(filepath.Join(out, "fixtures/broken.py")); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(root, "broken.py"), []byte("changed"), 0600)
	next, e := Prepare(context.Background(), root, s)
	if e != nil || next.Digest == p.Digest {
		t.Fatal("fixture change not pinned", e)
	}
	if e = Materialize(context.Background(), root, filepath.Join(t.TempDir(), "new"), p); e == nil {
		t.Fatal("stale fixture accepted")
	}
	os.WriteFile(filepath.Join(out, "fixtures/broken.py"), []byte("changed"), 0600)
	if e = VerifySnapshot(out, p); e == nil {
		t.Fatal("snapshot fixture change accepted")
	}
	s.FixtureFiles = []string{"server.py"}
	if _, e = Prepare(context.Background(), root, s); e == nil {
		t.Fatal("overlapping source/fixture accepted")
	}
}
