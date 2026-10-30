package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceJSONRejectsAmbiguousOrNonfiniteReceipts(t *testing.T) {
	for _, raw := range []string{`{"passed":false,"passed":true}`, `{"passed":false,"Passed":true}`, `{"nested":{"calls":1,"CALLS":0}}`, `{"cost":1e999}`, `{"a":1} {"b":2}`, strings.Repeat("[", 34) + "0" + strings.Repeat("]", 34)} {
		if validateEvidenceJSON([]byte(raw)) == nil {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{`{"cost":null,"samples":[{"a":0},{"a":1}],"text":"keep"}`, `{"passed":true}`, `{"token":1000000000}`} {
		if e := validateEvidenceJSON([]byte(raw)); e != nil {
			t.Fatal(raw, e)
		}
	}
}
func TestInspectDuplicateFieldsCannotForgeSuccess(t *testing.T) {
	for _, name := range []string{"experiment.json", "finite-a001/result.json", "finite-a001/model-usage.json", "finite-a001/agent-phase-usage.json"} {
		t.Run(name, func(t *testing.T) {
			d := recordedFixture(t, "")
			bodies := map[string]string{
				"experiment.json":                    `{"attempts":[{"attempt_id":"finite-a001","passed":true,"verified":true}],"passed":false,"Passed":true,"stop":"verified_repair"}`,
				"finite-a001/result.json":            `{"passed":false,"passed":true,"scored":true}`,
				"finite-a001/model-usage.json":       `{"calls":1,"calls":0}`,
				"finite-a001/agent-phase-usage.json": `{"current":"diagnosis","Current":"submitted"}`,
			}
			if e := os.WriteFile(filepath.Join(d, name), []byte(bodies[name]), 0600); e != nil {
				t.Fatal(e)
			}
			if code, _, _ := do("inspect-experiment", "--out", d); code != 3 {
				t.Fatal("ambiguous receipt admitted", code)
			}
		})
	}
}
