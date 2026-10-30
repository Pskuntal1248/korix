package dockerbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"text/template"
)

func TestSelectedDeclaredEnvironmentTemplateAndStrictResponses(t *testing.T) {
	b := NewOS("run-12345678", "unused")
	want := map[string]string{"DB_HOST": "db=value", "EMPTY": ""}
	seen := ""
	b.Exec = func(_ context.Context, a ...string) (string, error) {
		seen = a[3]
		tpl, e := template.New("docker").Funcs(template.FuncMap{"split": strings.Split, "json": func(v any) string { b, _ := json.Marshal(v); return string(b) }}).Parse(a[3])
		if e != nil {
			t.Fatal(e)
		}
		var out bytes.Buffer
		e = tpl.Execute(&out, map[string]any{"Config": map[string]any{"Env": []string{"DB_HOST=db=value", "EMPTY=", "PRIVATE_TOKEN=should-never-be-returned", "PATH=/bin"}}})
		if strings.Contains(out.String(), "should-never") || strings.Contains(a[3], "PRIVATE_TOKEN") {
			t.Fatal("nondeclared observation", out.String())
		}
		return out.String(), e
	}
	ok, e := b.DeclaredEnvironment(context.Background(), want)
	if e != nil || !ok || seen == "" {
		t.Fatal(ok, e)
	}
	for _, tc := range []struct {
		out       string
		violation bool
	}{{`"DB_HOST=db=value"`, true}, {`"DB_HOST=wrong"` + "\n" + `"EMPTY="`, true}, {`"DB_HOST=db=value"` + "\n" + `"DB_HOST=db=value"` + "\n" + `"EMPTY="`, true}, {`{}`, false}, {`"PRIVATE_TOKEN=x"`, false}, {strings.Repeat("x", 65537), false}} {
		b.Exec = func(context.Context, ...string) (string, error) { return tc.out, nil }
		ok, e := b.DeclaredEnvironment(context.Background(), want)
		if ok || tc.violation && (e != nil) || !tc.violation && (e == nil) {
			t.Fatal(tc, ok, e)
		}
	}
	calls := 0
	b.Exec = func(context.Context, ...string) (string, error) { calls++; return "", errors.New("unavailable") }
	if ok, e = b.DeclaredEnvironment(context.Background(), want); e == nil || ok {
		t.Fatal(ok, e)
	}
	if ok, e = b.DeclaredEnvironment(context.Background(), nil); e != nil || !ok || calls != 1 {
		t.Fatal(ok, e, calls)
	}
	if _, e = b.DeclaredEnvironment(context.Background(), map[string]string{"SECRET_KEY": "x"}); e == nil || calls != 1 {
		t.Fatal("secret-shaped key inspected")
	}
}
