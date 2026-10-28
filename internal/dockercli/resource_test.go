package dockercli

import (
	"os/exec"
	"strings"
	"testing"
)

func TestResourceCaptureBoundsAndNoErrorText(t *testing.T) {
	out, e := captureResource(exec.Command("sh", "-c", `printf '{"cpu":1}'; printf private >&2`))
	if e != nil || out != `{"cpu":1}` {
		t.Fatal(out, e)
	}
	for _, script := range []string{`head -c 20000 /dev/zero`, `printf private >&2;exit 2`} {
		out, e = captureResource(exec.Command("sh", "-c", script))
		if e == nil || out != "" || strings.Contains(e.Error(), "private") {
			t.Fatal(out, e)
		}
	}
}
