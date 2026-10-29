package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pskuntal1248/korix/internal/datagen"
	"github.com/Pskuntal1248/korix/internal/repoinfer"
	"github.com/Pskuntal1248/korix/internal/schemadisc"
)

// maxSchemaFileBytes mirrors the bounded read used by inference; DDL text
// beyond it is truncated by schemadisc with a reported issue.
const maxSchemaFileBytes = 1 << 20

// dataPlanCmd joins the repo-first flow without disclosure: inference finds
// the schema/migration files, schemadisc parses their text, datagen emits
// the fail-closed generation plan. Nothing executes, nothing uploads, no
// key is read. Exit 3 when inference finds no schema or the plan is
// blocked; the report still prints either way.
func dataPlanCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("data-plan", flag.ContinueOnError)
	fs.SetOutput(errw)
	rows := fs.Int("rows", 25, "rows per table in the proposed plan (clamped by datagen)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix data-plan [--rows N] <project directory>")
		return 2
	}
	root := fs.Arg(0)
	p, err := repoinfer.Propose(context.Background(), root)
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	rep := struct {
		APIVersion  string       `json:"api_version"`
		SchemaFiles []string     `json:"schema_files"`
		Plan        datagen.Plan `json:"plan"`
		Note        string       `json:"note"`
	}{APIVersion: "korix/data-plan-v1alpha1", SchemaFiles: p.Data.SchemaPaths,
		Note: "non-executing proposal: no data was generated, no schema left the machine, no key was read; blockers and preconditions are part of the plan"}
	if len(p.Data.SchemaPaths) == 0 {
		rep.Plan = datagen.Plan{APIVersion: datagen.Version, Limits: []string{"inference found no schema or migration files; nothing to plan"}}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		enc.Encode(rep)
		return 3
	}
	files := map[string]string{}
	for _, rel := range p.Data.SchemaPaths {
		clean := filepath.Clean(rel)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			fmt.Fprintf(errw, "schema path %q escapes the project root; refusing to read\n", rel)
			return 3
		}
		b, err := os.ReadFile(filepath.Join(root, clean))
		if err != nil {
			fmt.Fprintf(errw, "schema file %s: %v\n", rel, err)
			return 3
		}
		if len(b) > maxSchemaFileBytes {
			b = b[:maxSchemaFileBytes]
		}
		files[rel] = string(b)
	}
	d := schemadisc.Parse(files)
	rep.Plan = datagen.BuildPlan(d, *rows)
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return 3
	}
	if len(rep.Plan.Blockers) > 0 {
		return 3
	}
	return 0
}
