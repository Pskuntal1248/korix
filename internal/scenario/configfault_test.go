package scenario

import (
	"strings"
	"testing"
)

func TestConfigFailureSource(t *testing.T) {
	cases := []struct {
		name   string
		params map[string]string
		source string
		bad    string // substring of the expected validation problem, "" = valid
	}{
		{"env by default", map[string]string{"key": "DB_HOST", "value": "nowhere"}, "env", ""},
		{"file when file given", map[string]string{"file": "config/app.yaml", "key": "db_host", "value": "x"}, "file", ""},
		{"explicit env", map[string]string{"source": "env", "key": "A_B", "value": "x"}, "env", ""},
		{"explicit file needs file", map[string]string{"source": "file", "key": "a", "value": "x"}, "file", "params.file"},
		{"env rejects file", map[string]string{"source": "env", "file": "a.yaml", "key": "A", "value": "x"}, "env", "not allowed"},
		{"bad env name", map[string]string{"key": "1BAD=x", "value": "x"}, "env", "environment variable name"},
		{"unknown source", map[string]string{"source": "vault", "key": "A", "value": "x"}, "vault", "env or file"},
		{"key required", map[string]string{"value": "x"}, "env", "params.key"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := Fault{ID: "f", Type: FaultConfigFailure, Target: "app", Params: c.params}
			if got := f.ConfigSource(); got != c.source {
				t.Fatalf("source=%q want %q", got, c.source)
			}
			var probs []string
			add := func(field, msg string, a ...any) { probs = append(probs, field+" "+msg) }
			if f.Params["key"] == "" || f.Params["value"] == "" {
				add("params."+map[bool]string{true: "key", false: "value"}[f.Params["key"] == ""], "is required")
			}
			validateConfigFailure("faults[0]", f, add)
			joined := strings.Join(probs, ";")
			if c.bad == "" && joined != "" {
				t.Fatalf("unexpected problems: %s", joined)
			}
			if c.bad != "" && !strings.Contains(joined, c.bad) {
				t.Fatalf("want problem containing %q, got %q", c.bad, joined)
			}
		})
	}
}

func TestDescribeConfigFailure(t *testing.T) {
	f := Fault{ID: "c", Type: FaultConfigFailure, Target: "app", Params: map[string]string{"key": "DB_HOST", "value": "nowhere"}}
	if got := f.Describe(); !strings.Contains(got, "set DB_HOST=<redacted> in env (default)") {
		t.Fatal(got)
	}
	if strings.Contains(f.Describe(), "nowhere") {
		t.Fatal("value must not appear in the plan line")
	}
	f.Params = map[string]string{"source": "file", "file": "a.yaml", "key": "k", "value": "v"}
	if got := f.Describe(); !strings.Contains(got, "in file") || strings.Contains(got, "(default)") {
		t.Fatal(got)
	}
}
