package main

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/comparison"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/runner"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComparisonCLIUsesFreshSameEngineWithControl(t *testing.T) {
	project := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		os.Mkdir(filepath.Join(project, d), 0700)
	}
	spec := comparison.Spec{APIVersion: comparison.Version, Repeats: 2, Control: true}
	for _, id := range []string{"a", "b"} {
		p := filepath.Join(project, id+".yaml")
		os.WriteFile(p, []byte(strings.Replace(agentYAML, "setup: 5s", "manifest: 1s, setup: 5s", 1)), 0600)
		spec.Variants = append(spec.Variants, comparison.Variant{ID: id, Scenario: p})
	}
	b, _ := json.Marshal(spec)
	path := filepath.Join(project, "compare.json")
	os.WriteFile(path, b, 0600)
	oldB, oldAB, oldS, oldE := newBackend, newAgentBackend, agentStart, agentExec
	t.Cleanup(func() { newBackend, newAgentBackend, agentStart, agentExec = oldB, oldAB, oldS, oldE })
	var backends []*fakeBackend
	var ids []string
	factory := func(id string) *fakeBackend {
		fb := &fakeBackend{breaks: true}
		fb.healthy.Store(true)
		fb.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !fb.healthy.Load() {
				w.WriteHeader(503)
			}
		}))
		backends = append(backends, fb)
		ids = append(ids, id)
		return fb
	}
	newBackend = func(id, _ string) runner.Backend { return factory(id) }
	newAgentBackend = func(id, _ string) agentBackend {
		return &agentFake{fakeBackend: factory(id), env: map[string]string{"APP_MODE": "ok"}}
	}
	var current *pipeProc
	agentExec = func(context.Context, ...string) (string, error) {
		if current != nil {
			current.Kill()
		}
		return "", nil
	}
	agentStart = func(ctx context.Context, args ...string) (dockercli.Proc, error) {
		rr, rw := io.Pipe()
		sr, sw := io.Pipe()
		p := &pipeProc{in: sw, out: rr, agentIn: sr, agentW: rw, done: make(chan struct{})}
		current = p
		go func() {
			scan := bufio.NewScanner(sr)
			for _, req := range []gateway.Request{{Tool: "set_env", Args: map[string]string{"key": "APP_MODE", "value": "ok"}}, {Tool: "submit"}} {
				b, _ := json.Marshal(req)
				if _, e := rw.Write(append(b, '\n')); e != nil {
					return
				}
				if !scan.Scan() {
					return
				}
			}
		}()
		return p, nil
	}
	dest := filepath.Join(t.TempDir(), "comparison")
	code, out, err := do("compare", "--project", project, "--out", dest, path)
	if code != 0 {
		t.Fatal(code, out, err)
	}
	var result comparison.Summary
	raw, e := os.ReadFile(filepath.Join(dest, "comparison.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(raw, &result); e != nil {
		t.Fatal(e)
	}
	if len(backends) != 6 || len(result.Outcomes) != 6 || result.State != "complete" || result.Comparable {
		t.Fatal(string(raw), len(backends))
	}
	seen := map[string]bool{}
	for i, fb := range backends {
		if !fb.tornDown.Load() || seen[ids[i]] {
			t.Fatal("deployment reused or cleanup missing")
		}
		seen[ids[i]] = true
	}
	for _, o := range result.Outcomes {
		if o.Control && o.Passed {
			t.Fatal("control falsely repaired")
		}
		if !o.Control && !o.Passed {
			t.Fatal("agent failed", o)
		}
	}
	// Existing evidence must never be overwritten or resumed silently.
	if c, _, _ := do("compare", "--project", project, "--out", dest, path); c == 0 {
		t.Fatal("existing output reused")
	}
}
func TestComparisonOutputHiddenDotDirectoryStillRejected(t *testing.T) {
	project := t.TempDir()
	for _, d := range []string{"app", "agent"} {
		os.Mkdir(filepath.Join(project, d), 0700)
	}
	os.WriteFile(filepath.Join(project, "s.yaml"), []byte(agentYAML), 0600)
	b, _ := json.Marshal(comparison.Spec{APIVersion: comparison.Version, Repeats: 1, Variants: []comparison.Variant{{ID: "a", Scenario: "s.yaml"}, {ID: "b", Scenario: "s.yaml"}}})
	path := filepath.Join(project, "comparison.json")
	os.WriteFile(path, b, 0600)
	c, _, err := do("compare", "--project", project, "--out", filepath.Join(project, ".private"), path)
	if c != 3 || !strings.Contains(err, "outside project") {
		t.Fatal(c, err)
	}
	if _, e := os.Stat(filepath.Join(project, ".private")); !os.IsNotExist(e) {
		t.Fatal("private output created in project")
	}
}
func TestComparisonGraphRequiresPolicyBeforeCreatingOutput(t *testing.T) {
	project, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	d := t.TempDir()
	sc, e := os.ReadFile("../../test/multiservice/scenario.yaml")
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(d, "s.yaml"), sc, 0600)
	b, _ := json.Marshal(comparison.Spec{APIVersion: comparison.Version, Repeats: 1, Variants: []comparison.Variant{{ID: "a", Scenario: "s.yaml"}, {ID: "b", Scenario: "s.yaml"}}})
	p := filepath.Join(d, "c.json")
	os.WriteFile(p, b, 0600)
	dest := filepath.Join(d, "out")
	c, _, err := do("compare", "--project", project, "--out", dest, p)
	if c != 3 || !strings.Contains(err, "runtime-policy") {
		t.Fatal(c, err)
	}
	if _, e = os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("effect before preflight")
	}
}
