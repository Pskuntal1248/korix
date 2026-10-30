package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Pskuntal1248/korix/internal/datagen"
)

// dataGenerateCmd executes a REVIEWED datagen plan against the Mockaroo
// generate.json endpoint through the bounded adapter and writes the
// validated rows next to the plan. Consent is explicit and bound: the
// operator must pass the plan's SHA-256 via --confirm-schema-disclosure
// (the plan's inline field specs disclose table/column names and types to
// the endpoint) and supply the API key via the named environment variable -
// keys never appear on the command line, in logs or in errors. Real
// execution against the live endpoint is the gated action; this command
// performs it only when the operator runs it.
func dataGenerateCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("data-generate", flag.ContinueOnError)
	fs.SetOutput(errw)
	planPath := fs.String("plan", "", "reviewed datagen plan JSON (required)")
	outPath := fs.String("out", "", "where to write the validated rows JSON (required)")
	keyEnv := fs.String("key-env", "", "environment variable holding the Mockaroo API key (required; never a flag value)")
	confirm := fs.String("confirm-schema-disclosure", "", "SHA-256 of the exact reviewed plan file; binds consent to that plan's inline field specs (required)")
	baseURL := fs.String("base-url", "", "override the generate endpoint base (testing)")
	confirmKeys := fs.Bool("confirm-surrogate-keys", false, "operator confirms each integer PK is a surrogate key (required)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *planPath == "" || *outPath == "" || *keyEnv == "" || *confirm == "" || !*confirmKeys {
		fmt.Fprintln(errw, "usage: korix data-generate --plan plan.json --out rows.json --key-env ENV --confirm-schema-disclosure SHA256 --confirm-surrogate-keys [--base-url URL]")
		return 2
	}
	pb, err := os.ReadFile(*planPath)
	if err != nil {
		fmt.Fprintln(errw, "read plan:", err)
		return 2
	}
	sum := sha256.Sum256(pb)
	if hex.EncodeToString(sum[:]) != *confirm {
		fmt.Fprintln(errw, "plan digest does not match --confirm-schema-disclosure; review the exact plan you consent to disclose")
		return 3
	}
	var plan datagen.Plan
	if err := json.Unmarshal(pb, &plan); err != nil {
		fmt.Fprintln(errw, "parse plan:", err)
		return 2
	}
	key := os.Getenv(*keyEnv)
	if key == "" {
		fmt.Fprintf(errw, "environment variable %s holds no key\n", *keyEnv)
		return 3
	}
	fetch, err := datagen.FetchAPI(datagen.HTTPOpts{BaseURL: *baseURL, Key: key})
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	rows, ls, err := datagen.GenerateRows(context.Background(), plan, fetch, *confirmKeys)
	if err != nil {
		fmt.Fprintln(errw, "generation refused or failed:", err)
		return 3
	}
	rb, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		fmt.Fprintln(errw, err)
		return 3
	}
	if err := os.WriteFile(*outPath, rb, 0o600); err != nil {
		fmt.Fprintln(errw, err)
		return 2
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"generated": true,
		"rows_file": *outPath,
		"tables":    ls.SortedTables(),
		"note":      "rows validated against the reviewed plan fail-closed; load with korix data-load against a confirmed scratch target",
	})
	return 0
}
