package scenario

import (
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func parse(t *testing.T, y string) *Scenario {
	t.Helper()
	s, err := Parse(strings.NewReader(y))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return s
}

func TestExamplesAreValid(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.yaml")
	if len(files) < 3 {
		t.Fatalf("expected example files, found %d", len(files))
	}
	for _, f := range files {
		s, err := Load(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if err := s.Validate(); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

const base = `
apiVersion: korix/v1alpha1
kind: Scenario
metadata: {name: t}
mode: custom_fault
app:
  build: {context: ., port: 80}
  health: {path: /h}
faults:
  - {id: f1, type: process_kill, target: app, params: {mode: crash}}
agent: {runtime: python, entrypoint: a.py, tools: [shell, submit]}
checks:
  - {id: c1, type: http, path: /h}
limits: {setup: 1m, agent: 1m, grade: 1m}
`

func TestBaseIsValid(t *testing.T) {
	if err := parse(t, base).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRejections(t *testing.T) {
	cases := []struct {
		name, from, to, want string
	}{
		{"bad version", "korix/v1alpha1", "korix/v9", "apiVersion"},
		{"bad name", "{name: t}", "{name: Bad_Name}", "metadata.name"},
		{"unknown mode", "mode: custom_fault", "mode: chaos", "unknown mode"},
		{"two app sources", "build: {context: ., port: 80}", "build: {context: ., port: 80}\n  image: x\n  port: 1", "exactly one"},
		{"path escape", "context: .", "context: ../../etc", "app.build.context"},
		{"absolute path", "context: .", "context: /etc", "app.build.context"},
		{"bad port", "port: 80}", "port: 0}", "app.build.port"},
		{"health path", "path: /h}\nfaults", "path: h}\nfaults", "app.health.path"},
		{"unknown fault", "type: process_kill", "type: meteor", "unknown fault type"},
		{"missing target", "target: app", "target: nope", "does not exist"},
		{"no checks", "  - {id: c1, type: http, path: /h}", "", "at least one check"},
		{"unknown tool", "[shell, submit]", "[shell, submit, sudo]", "unknown tool"},
		{"no submit", "[shell, submit]", "[shell]", "must include submit"},
		{"bad runtime", "runtime: python", "runtime: ruby", "agent.runtime"},
		{"no setup limit", "setup: 1m, ", "", "limits.setup"},
		{"no agent limit", "agent: 1m, ", "", "limits.agent"},
		{"http with run", "type: http, path: /h", "type: http, path: /h, run: ls", "not valid for an http"},
		{"bad http status", "type: http, path: /h", "type: http, path: /h, status: 99", "valid HTTP status"},
		{"empty data", "health: {path: /h}", "health: {path: /h}\n  data: {}", "app.data"},
		{"missing fault param", "type: process_kill", "type: network_block", "params.to"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			y := strings.Replace(base, c.from, c.to, 1)
			if y == base {
				t.Fatalf("test bug: %q not found", c.from)
			}
			s, err := Parse(strings.NewReader(y))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			err = s.Validate()
			if err == nil {
				t.Fatalf("expected error containing %q", c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not contain %q", err, c.want)
			}
		})
	}
}

func TestReportsAllProblems(t *testing.T) {
	y := strings.NewReplacer("korix/v1alpha1", "x", "kind: Scenario", "kind: Nope", "type: process_kill", "type: meteor").Replace(base)
	err := parse(t, y).Validate()
	ve, ok := err.(*ValidationError)
	if !ok || len(ve.Problems) < 3 {
		t.Fatalf("want >=3 problems, got %v", err)
	}
}

func TestModeRules(t *testing.T) {
	t.Run("resilience rejects agent", func(t *testing.T) {
		y := strings.Replace(base, "mode: custom_fault", "mode: resilience", 1)
		err := parse(t, y).Validate()
		if err == nil || !strings.Contains(err.Error(), "no agent runs") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("resilience without agent ok", func(t *testing.T) {
		y := strings.Replace(base, "mode: custom_fault", "mode: resilience", 1)
		y = strings.Replace(y, "agent: {runtime: python, entrypoint: a.py, tools: [shell, submit]}\n", "", 1)
		y = strings.Replace(y, "agent: 1m, ", "", 1)
		if err := parse(t, y).Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("custom needs agent", func(t *testing.T) {
		y := strings.Replace(base, "agent: {runtime: python, entrypoint: a.py, tools: [shell, submit]}\n", "", 1)
		err := parse(t, y).Validate()
		if err == nil || !strings.Contains(err.Error(), "agent: is required") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("benchmark needs two variants", func(t *testing.T) {
		y := strings.Replace(base, "mode: custom_fault", "mode: benchmark", 1) +
			"benchmark:\n  variants:\n    - {name: only}\n"
		err := parse(t, y).Validate()
		if err == nil || !strings.Contains(err.Error(), "at least 2 variants") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("benchmark env: literal credential rejected, reference allowed", func(t *testing.T) {
		mk := func(env string) error {
			y := strings.Replace(base, "mode: custom_fault", "mode: benchmark", 1) +
				"benchmark:\n  variants:\n    - {name: a, env: " + env + "}\n    - {name: b}\n"
			return parse(t, y).Validate()
		}
		if err := mk("{OPENAI_API_KEY: x}"); err == nil || !strings.Contains(err.Error(), "credential") {
			t.Fatalf("literal under a key-like name must fail: %v", err)
		}
		if err := mk("{OPENAI_API_KEY: '${OPENAI_API_KEY}'}"); err != nil {
			t.Fatalf("a ${VAR} reference must be allowed: %v", err)
		}
		if err := mk("{SOME_SETTING: 'sk-abcdefghijklmnopqrstuvwxyz'}"); err == nil {
			t.Fatal("a key-shaped value must fail even under an innocent name")
		}
		if err := mk("{TEMPERATURE: '0.2'}"); err != nil {
			t.Fatalf("ordinary settings must pass: %v", err)
		}
	})
	t.Run("benchmark block outside benchmark", func(t *testing.T) {
		y := base + "benchmark:\n  variants:\n    - {name: a}\n    - {name: b}\n"
		err := parse(t, y).Validate()
		if err == nil || !strings.Contains(err.Error(), "only valid in benchmark") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("incident mode needs id and forbids faults", func(t *testing.T) {
		y := strings.Replace(base, "mode: custom_fault", "mode: incident_library", 1)
		err := parse(t, y).Validate()
		if err == nil || !strings.Contains(err.Error(), "incident.id") || !strings.Contains(err.Error(), "not allowed in incident_library") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"empty":         "",
		"unknown field": strings.Replace(base, "health: {path: /h}", "heatlh: {path: /h}", 1),
		"bad duration":  strings.Replace(base, "setup: 1m", "setup: soon", 1),
		"negative":      strings.Replace(base, "setup: 1m", "setup: -5s", 1),
		"two docs":      base + "\n---\n" + base,
		"not yaml":      "a: [",
		"alias":         strings.Replace(base, "health: {path: /h}", "health: &h {path: /h}", 1),
		"duplicate key": strings.Replace(base, "mode: custom_fault", "mode: custom_fault\nmode: resilience", 1),
	}
	for n, y := range cases {
		t.Run(n, func(t *testing.T) {
			if _, err := Parse(strings.NewReader(y)); err == nil {
				t.Fatal("expected parse error")
			}
		})
	}
}

func TestParseTooLarge(t *testing.T) {
	if _, err := Parse(strings.NewReader(strings.Repeat("#", 1<<20+10))); err == nil {
		t.Fatal("expected size error")
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml")); !os.IsNotExist(err) {
		t.Fatalf("got %v", err)
	}
}

func TestAliasBombRejected(t *testing.T) {
	y := "a: &a [x,x,x,x,x,x,x,x,x]\nb: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a]\nc: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b]\n"
	if _, err := Parse(strings.NewReader(y)); err == nil || !strings.Contains(err.Error(), "anchors and aliases") {
		t.Fatalf("got %v", err)
	}
}

func TestCheckPathsSymlinkContainment(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	os.MkdirAll(filepath.Join(root, "app"), 0o755)
	os.WriteFile(filepath.Join(outside, "secret.sql"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(root, "docker-compose.yml"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(root, "agent.py"), []byte("x"), 0o600)
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}

	y := strings.NewReplacer("build: {context: ., port: 80}", "build: {context: app, port: 80}", "a.py", "agent.py").Replace(base)
	s := parse(t, y)
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckPaths(root); err != nil {
		t.Fatalf("contained paths must pass: %v", err)
	}

	// "linked/secret.sql" is a clean relative path, so Validate accepts it...
	esc := strings.Replace(y, "health: {path: /h}", "health: {path: /h}\n  data: {schema: linked/secret.sql}", 1)
	s = parse(t, esc)
	if err := s.Validate(); err != nil {
		t.Fatalf("lexically clean path should pass Validate: %v", err)
	}
	// ...but CheckPaths sees where it really points.
	err := s.CheckPaths(root)
	if err == nil || !strings.Contains(err.Error(), "outside the project through a symlink") {
		t.Fatalf("symlink escape must be caught: %v", err)
	}

	missing := strings.Replace(y, "health: {path: /h}", "health: {path: /h}\n  data: {fixtures: nope.json}", 1)
	if err := parse(t, missing).CheckPaths(root); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing file must be reported: %v", err)
	}
}

func TestFaultsInOrderIsStableAndDoesNotMutate(t *testing.T) {
	s := &Scenario{Faults: []Fault{
		{ID: "late", At: Duration{Duration: 10}},
		{ID: "a", At: Duration{Duration: 1}},
		{ID: "b", At: Duration{Duration: 1}},
	}}
	got := s.FaultsInOrder()
	if got[0].ID != "a" || got[1].ID != "b" || got[2].ID != "late" {
		t.Fatalf("order = %v", got)
	}
	if s.Faults[0].ID != "late" {
		t.Fatal("FaultsInOrder must not reorder the scenario")
	}
}

func TestExpectValidation(t *testing.T) {
	y := strings.Replace(base, "type: process_kill, target: app, params: {mode: crash}}", "type: process_kill, target: app, params: {mode: crash}, expect: [c1]}", 1)
	s := parse(t, y)
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := s.ExpectedFailures(); len(got) != 1 || got[0] != "c1" {
		t.Fatalf("got %v", got)
	}
	bad := parse(t, strings.Replace(y, "expect: [c1]", "expect: [nope]", 1))
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "faults[0].expect[0]") {
		t.Fatalf("unknown expected check must be rejected: %v", err)
	}
}

func TestProcessKillParams(t *testing.T) {
	mk := func(params string) string {
		return strings.Replace(base, "type: process_kill, target: app, params: {mode: crash}", "type: process_kill, target: app"+params, 1)
	}
	ok := map[string]string{
		"no params (crash by default)": "",
		"explicit crash":               ", params: {mode: crash}",
		"graceful default grace":       ", params: {mode: graceful}",
		"graceful with grace":          ", params: {mode: graceful, grace: 30s}",
	}
	for name, p := range ok {
		if err := parse(t, mk(p)).Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := map[string]string{
		"unknown mode":           ", params: {mode: term}",
		"grace without graceful": ", params: {grace: 5s}",
		"grace with crash":       ", params: {mode: crash, grace: 5s}",
		"grace too long":         ", params: {mode: graceful, grace: 10m}",
		"grace unparsable":       ", params: {mode: graceful, grace: soon}",
		"grace too short":        ", params: {mode: graceful, grace: 10ms}",
	}
	for name, p := range bad {
		if err := parse(t, mk(p)).Validate(); err == nil {
			t.Errorf("%s: expected a validation error", name)
		}
	}
}

func TestJSONOracleSchemaConstraints(t *testing.T) {
	for _, check := range []Check{{ID: "x", Type: CheckHTTP, Path: "/", JSONEquals: `{"id":1,"id":1}`}, {ID: "x", Type: CheckHTTP, Path: "/", Body: "x", JSONEquals: `{}`}, {ID: "x", Type: CheckHTTP, Path: "/", JSONRecords: &JSONRecords{Expected: `[{"id":1},{"id":1}]`, Keys: []string{"id"}}}, {ID: "x", Type: CheckCommand, Run: "true", JSONEquals: `{}`}} {
		s := &Scenario{APIVersion: APIVersion, Kind: Kind, Mode: ModeResilience, Metadata: Metadata{Name: "json-oracle"}, App: App{Image: "test", Port: 80, Health: Health{Path: "/"}}, Faults: []Fault{{ID: "kill", Type: FaultProcessKill, Target: "app"}}, Checks: []Check{check}, Limits: Limits{Setup: Duration{time.Second}, Grade: Duration{time.Second}}}
		if e := s.Validate(); e == nil {
			t.Fatal(check)
		}
	}
}

func TestPostgresLockWorkTimingContract(t *testing.T) {
	for _, timing := range []string{"", "after-fault", "during-repair", "after-repair"} {
		s, e := Load("../../test/multiservice/postgres-scenario.yaml")
		if e != nil {
			t.Fatal(e)
		}
		s.Faults = []Fault{{ID: "lock", Type: FaultPostgresLock, Target: "db", Params: map[string]string{"table": "records"}, Expect: []string{"up"}}}
		s.Stability = &Stability{Samples: 5, Interval: Duration{Duration: 2 * time.Second}}
		s.Limits.Agent.Duration = 90 * time.Second
		s.Limits.Grade.Duration = 30 * time.Second
		s.App.Data.Acknowledged = &ackwork.Config{Fixture: "old.json", Path: "/write", Timing: timing}
		if timing == "after-repair" {
			s.App.Data.Acknowledged.ReadPath = "/records"
		}
		e = s.Validate()
		if timing == "" && e != nil {
			t.Fatal("pre-fault accepted rows rejected", e)
		}
		if timing == "" {
			s.App.Data.Fresh = &ackwork.Config{Fixture: "fresh.json", Path: "/write", Timing: "after-repair", ReadPath: "/records"}
			if e := s.Validate(); e != nil {
				t.Fatal("joined lock writes rejected", e)
			}
			s.App.Data.Acknowledged = nil
			if e := s.Validate(); e == nil || !strings.Contains(e.Error(), "no fault-time writes") {
				t.Fatal("fresh without original ACK accepted", e)
			}
		}

		if timing != "" && (e == nil || !strings.Contains(e.Error(), "no fault-time writes")) {
			t.Fatal("unsupported lock timing", timing, e)
		}
	}
}
