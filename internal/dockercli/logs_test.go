package dockercli

import (
	"os/exec"
	"strings"
	"testing"
)

func TestServiceLogCaptureBoundedCombinedAndErrors(t *testing.T) {
	c := exec.Command("sh", "-c", `printf 'stdout\n'; printf 'stderr\n' >&2`)
	out, tr, e := captureServiceLogs(c)
	if e != nil || tr || !strings.Contains(out, "stdout") || !strings.Contains(out, "stderr") {
		t.Fatal(out, tr, e)
	}
	c = exec.Command("sh", "-c", `head -c 20000 /dev/zero; printf END`)
	out, tr, e = captureServiceLogs(c)
	if e != nil || !tr || len(out) != 8192 || !strings.HasSuffix(out, "END") {
		t.Fatal(len(out), tr, e)
	}
	out, _, e = captureServiceLogs(exec.Command("sh", "-c", `echo private-error >&2;exit 2`))
	if e == nil || out != "" {
		t.Fatal(out, e)
	}
}
func TestTailCaptureExactBoundary(t *testing.T) {
	w := &tailCapture{limit: 4}
	w.Write([]byte("abcd"))
	if w.truncated {
		t.Fatal("false truncation")
	}
	w.Write([]byte("e"))
	if string(w.data) != "bcde" || !w.truncated {
		t.Fatal(w)
	}
}
