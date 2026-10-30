package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// The repo-first join: from a repository directory to a fail-closed
// generation plan with no fixture wiring, no execution, no disclosure.
func TestDataPlanJoinsInferenceToDatagen(t *testing.T) {
	app := filepath.Join("..", "..", "test", "flaskr-model", "app")
	var out, errw strings.Builder
	// flaskr carries UNIQUE(username): unmodeled, so the plan must be
	// blocked and the command exits 3 after printing it.
	rc := dataPlanCmd([]string{app}, &out, &errw)
	if rc != 3 {
		t.Fatalf("a constrained schema must exit 3, got %d (%s)", rc, errw.String())
	}
	var rep struct {
		SchemaFiles []string `json:"schema_files"`
		Plan        struct {
			Blockers      []string `json:"blockers"`
			Preconditions []struct {
				Kind string `json:"kind"`
			} `json:"preconditions"`
		} `json:"plan"`
	}
	if err := json.Unmarshal([]byte(out.String()), &rep); err != nil {
		t.Fatalf("report must be JSON: %v\n%s", err, out.String())
	}
	if len(rep.SchemaFiles) != 1 || !strings.HasSuffix(rep.SchemaFiles[0], "schema.sql") {
		t.Fatalf("inference must find the flaskr schema: %v", rep.SchemaFiles)
	}
	joined := strings.Join(rep.Plan.Blockers, " ")
	if !strings.Contains(joined, "UNIQUE(username)") {
		t.Fatalf("the discovered constraint must block: %v", rep.Plan.Blockers)
	}
	if len(rep.Plan.Preconditions) == 0 {
		t.Fatal("preconditions must be part of the printed plan")
	}
}

func TestDataPlanWithoutSchemaExits3(t *testing.T) {
	dir := t.TempDir()
	var out, errw strings.Builder
	if rc := dataPlanCmd([]string{dir}, &out, &errw); rc != 3 {
		t.Fatalf("no schema found is a refusal, got %d", rc)
	}
}
