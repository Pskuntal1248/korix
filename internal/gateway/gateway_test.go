package gateway

import (
	"errors"
	"strings"
	"testing"
)

func pol(t *testing.T, tools []string, roots []string) *Policy {
	t.Helper()
	p, err := NewPolicy(tools, roots, Limits{MaxCommand: 20, MaxWrite: 10, MaxOutput: 8})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPolicyRefusals(t *testing.T) {
	p := pol(t, []string{ToolShell, ToolReadFile, ToolWriteFile, ToolSetEnv}, []string{"/app/config"})
	bad := map[string]Request{
		"tool not allowlisted":  {Tool: ToolLogs},
		"unknown tool":          {Tool: "docker"},
		"empty command":         {Tool: ToolShell, Args: map[string]string{"command": "  "}},
		"long command":          {Tool: ToolShell, Args: map[string]string{"command": strings.Repeat("a", 21)}},
		"relative read":         {Tool: ToolReadFile, Args: map[string]string{"path": "etc/passwd"}},
		"traversal read":        {Tool: ToolReadFile, Args: map[string]string{"path": "/app/../etc/passwd"}},
		"unclean read":          {Tool: ToolReadFile, Args: map[string]string{"path": "/app//x"}},
		"write outside root":    {Tool: ToolWriteFile, Args: map[string]string{"path": "/etc/passwd", "content": "x"}},
		"write sibling prefix":  {Tool: ToolWriteFile, Args: map[string]string{"path": "/app/config-evil/x", "content": "x"}},
		"write traversal":       {Tool: ToolWriteFile, Args: map[string]string{"path": "/app/config/../x", "content": "x"}},
		"write too big":         {Tool: ToolWriteFile, Args: map[string]string{"path": "/app/config/a", "content": strings.Repeat("x", 11)}},
		"set_env reserved":      {Tool: ToolSetEnv, Args: map[string]string{"key": "KORIX_X", "value": "v"}},
		"set_env equals in key": {Tool: ToolSetEnv, Args: map[string]string{"key": "A=B", "value": "v"}},
		"set_env empty key":     {Tool: ToolSetEnv, Args: map[string]string{"value": "v"}},
	}
	for name, r := range bad {
		if err := p.Check(r); !errors.Is(err, ErrDenied) {
			t.Errorf("%s: want ErrDenied, got %v", name, err)
		}
	}
	good := []Request{
		{Tool: ToolShell, Args: map[string]string{"command": "ls"}},
		{Tool: ToolReadFile, Args: map[string]string{"path": "/app/config/a.yaml"}},
		{Tool: ToolWriteFile, Args: map[string]string{"path": "/app/config/a.yaml", "content": "x"}},
		{Tool: ToolWriteFile, Args: map[string]string{"path": "/app/config", "content": "x"}},
		{Tool: ToolSetEnv, Args: map[string]string{"key": "DB_HOST", "value": "db"}},
	}
	for _, r := range good {
		if err := p.Check(r); err != nil {
			t.Errorf("%+v: %v", r, err)
		}
	}
}

func TestWriteRefusedWithoutWritableRoots(t *testing.T) {
	p := pol(t, []string{ToolWriteFile}, nil)
	err := p.Check(Request{Tool: ToolWriteFile, Args: map[string]string{"path": "/app/x", "content": "x"}})
	if !errors.Is(err, ErrDenied) || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("%v", err)
	}
}

func TestNewPolicyRejectsTyposAndBadRoots(t *testing.T) {
	if _, err := NewPolicy([]string{"shel"}, nil, Limits{}); err == nil {
		t.Error("unknown tool must error")
	}
	for _, r := range []string{"/", "app", "/app/", "/a/../b"} {
		if _, err := NewPolicy(nil, []string{r}, Limits{}); err == nil {
			t.Errorf("root %q must be rejected", r)
		}
	}
}

func TestRedactEnvAndAuditNeverLeakValues(t *testing.T) {
	env := map[string]string{"DB_HOST": "db", "API_TOKEN": "s3cr3t", "KORIX_FIXTURE_MODE": "x", "DB_PASSWORD": "p"}
	got := RedactEnv(env)
	if got["DB_HOST"] != "db" || got["API_TOKEN"] != "<redacted>" || got["DB_PASSWORD"] != "<redacted>" {
		t.Fatalf("%v", got)
	}
	if _, ok := got["KORIX_FIXTURE_MODE"]; ok {
		t.Fatal("Korix variables must not be shown")
	}
	if env["API_TOKEN"] != "s3cr3t" {
		t.Fatal("input must not be modified")
	}
	a := Audit(Request{Tool: ToolSetEnv, Args: map[string]string{"key": "K", "value": "topsecret"}})
	b := Audit(Request{Tool: ToolWriteFile, Args: map[string]string{"path": "/app/x", "content": "topsecret"}})
	c := Audit(Request{Tool: ToolShell, Args: map[string]string{"command": "echo topsecret"}})
	for _, s := range []string{a, b, c} {
		if strings.Contains(s, "topsecret") {
			t.Fatalf("audit leaks: %s", s)
		}
	}
}

func TestTruncateAndToken(t *testing.T) {
	p := pol(t, nil, nil)
	if got := p.Truncate("0123456789"); !strings.HasPrefix(got, "01234567\n[output truncated") {
		t.Fatal(got)
	}
	a, _ := NewToken()
	b, _ := NewToken()
	if len(a) != 64 || a == b || !TokenMatches(a, a) || TokenMatches(a, b) || TokenMatches("", "") {
		t.Fatal("token behavior")
	}
}

func TestHTTPObservationPolicy(t *testing.T) {
	p, err := NewPolicy([]string{ToolHTTPGet}, nil, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"http://127.0.0.1/", "//example.com/", "x", "/x#fragment", "/\nheader"} {
		if p.Check(Request{Tool: ToolHTTPGet, Args: map[string]string{"path": v}}) == nil {
			t.Fatalf("unsafe%s", v)
		}
	}
	if err := p.Check(Request{Tool: ToolHTTPGet, Args: map[string]string{"path": "/ready?details=1"}}); err != nil {
		t.Fatal(err)
	}
	if Audit(Request{Tool: ToolHTTPGet, Args: map[string]string{"path": "/?secret=value"}}) != "http_get (app-relative path redacted)" {
		t.Fatal("path leaked in audit")
	}
}

func TestSingleAppEnvMutationUsesExactBoundedSchema(t *testing.T) {
	p := pol(t, []string{ToolSetEnv}, nil)
	for _, args := range []map[string]string{
		{"key": "MODE"}, {"key": "MODE", "value": "ok", "service": "other"},
		{"key": "MODE", "value": strings.Repeat("x", 4097)},
		{"key": strings.Repeat("A", 129), "value": "ok"}, {"key": "bad-key", "value": "ok"},
		{"key": "0MODE", "value": "ok"},
	} {
		if err := p.Check(Request{Tool: ToolSetEnv, Args: args}); err == nil {
			t.Fatal("unsafe schema accepted", args)
		}
	}
	if err := p.Check(Request{Tool: ToolSetEnv, Args: map[string]string{"key": "MODE", "value": ""}}); err != nil {
		t.Fatal("explicit empty value should remain permitted", err)
	}
}
