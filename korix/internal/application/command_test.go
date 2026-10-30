package application

import (
	"strings"
	"testing"
)

func TestExplicitCommandArgsCompileAndCopy(t *testing.T) {
	text := strings.Replace(composeApp, "image: postgres:17", "image: postgres:17\n    command: [python, app.py, '--mode', 'test value']", 1)
	p, e := PrepareCompose([]byte(text), policy(), Capabilities{"build.local": true, "storage.run-volume": true})
	if e != nil || len(p.Application.Services[1].Command) != 4 {
		t.Fatal(p, e)
	}
	services := p.Application.Services
	one, e := Compile(services, policy(), Capabilities{"build.local": true, "storage.run-volume": true})
	if e != nil {
		t.Fatal(e)
	}
	services[1].Command[1] = "changed"
	if one.Services[1].Command[1] != "app.py" {
		t.Fatal("command alias")
	}
	two, e := Compile(services, policy(), Capabilities{"build.local": true, "storage.run-volume": true})
	if e != nil || one.Fingerprint == two.Fingerprint {
		t.Fatal("argv not fingerprinted", e)
	}
}
func TestUnsupportedCommandFormsRefused(t *testing.T) {
	for _, v := range []string{"python app.py", "[]", "null", "[python, 12]", "[python, true]", "['', app.py]", "[python, '${HOST}']"} {
		text := strings.Replace(composeApp, "image: postgres:17", "image: postgres:17\n    command: "+v, 1)
		if _, e := PrepareCompose([]byte(text), policy(), Capabilities{"build.local": true, "storage.run-volume": true}); e == nil {
			t.Fatal(v)
		}
	}
	for _, v := range [][]string{make([]string, 33), {"python", strings.Repeat("x", 4097)}, {"python", "newline\narg"}} {
		if ValidateCommand(v) == nil {
			t.Fatal("oversize/control accepted")
		}
	}
}
