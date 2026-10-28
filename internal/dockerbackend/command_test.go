package dockerbackend

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestCommandRetainedThroughConfigAndReset(t *testing.T) {
	f := &fake{}
	b, _ := setup(t, f)
	b.InitialCommand = []string{"python", "app.py", "literal with space"}
	c := context.Background()
	if e := b.Setup(c, scn("app:latest")); e != nil {
		t.Fatal(e)
	}
	b.InitialCommand[0] = "mutated"
	if _, e := b.SetEnv(c, "MODE", "fixed"); e != nil {
		t.Fatal(e)
	}
	if e := b.Reset(c); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(b.base.Command, []string{"python", "app.py", "literal with space"}) || !reflect.DeepEqual(b.cur.Command, b.base.Command) {
		t.Fatal("startup argv changed")
	}
	runs := 0
	for _, line := range f.calls {
		if strings.HasPrefix(line, "run ") && strings.Contains(line, "--name korix-app-") {
			runs++
			if !strings.HasSuffix(line, " python app.py literal with space") {
				t.Fatal("argv omitted", line)
			}
		}
	}
	if runs < 3 {
		t.Fatal("recreations missing", runs)
	}
}
