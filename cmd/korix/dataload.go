package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/datagen"
)

// applyScript executes one validated LoadScript against a local sqlite file
// inside a single transaction: per-table COUNT(*)==0 precondition, batched
// insert, then a post-commit count check. Any failure rolls back and exits
// non-zero with a JSON error on stdout. Identifiers are quoted; values are
// bound parameters, never interpolated.
const applyScript = `
import json, sqlite3, sys
db_path, payload = sys.argv[1], sys.argv[2]
script = json.loads(payload)
def qident(n):
    if '"' in n:
        raise ValueError("unsafe identifier " + n)
    return '"' + n + '"'
con = sqlite3.connect(db_path)
try:
    cur = con.cursor()
    cur.execute("PRAGMA foreign_keys = ON")
    # Read back BEFORE BEGIN: the pragma silently no-ops inside an active
    # transaction, so enforcement must be proven, not assumed.
    cur.execute("PRAGMA foreign_keys")
    if cur.fetchone()[0] != 1:
        raise ValueError("PRAGMA foreign_keys did not enable; refusing to load without FK enforcement")
    cur.execute("BEGIN")
    for ins in script["inserts"]:
        t = qident(ins["table"])
        cur.execute("SELECT COUNT(*) FROM " + t)
        if cur.fetchone()[0] != 0:
            raise ValueError("empty_target violated: " + ins["table"] + " not empty")
        cols = ", ".join(qident(c) for c in ins["columns"])
        ph = ", ".join("?" for _ in ins["columns"])
        cur.executemany("INSERT INTO " + t + " (" + cols + ") VALUES (" + ph + ")", ins["rows"])
    counts = {}
    for ins in script["inserts"]:
        cur.execute("SELECT COUNT(*) FROM " + qident(ins["table"]))
        n = cur.fetchone()[0]
        if n != len(ins["rows"]):
            raise ValueError("post-insert count mismatch on " + ins["table"])
        counts[ins["table"]] = n
    con.commit()
    print(json.dumps({"loaded": True, "counts": counts}))
except Exception as e:
    con.rollback()
    print(json.dumps({"loaded": False, "error": str(e)}))
    sys.exit(3)
finally:
    con.close()
`

var identOK = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// dataLoadCmd applies a reviewed, operator-confirmed datagen plan plus its
// generated rows to a local sqlite file the operator explicitly names AND
// explicitly attests is a scratch/disposable target. Scope is deliberately
// narrow: sqlite files only. The empty-target re-check is a consistency
// check, NOT a safety or authorization guarantee - an existing empty
// database can still be private or live, so the loader also requires
// --confirm-scratch-target and resolves symlinks to the real file before
// touching anything. The operator's instruction to build this loader is
// not permission to load real data. The apply runs in one transaction
// with PRAGMA foreign_keys=ON (read back and verified before BEGIN) and
// rolls back on any failure, including constraint violations. Nothing is
// sent anywhere: plan and rows are local files the operator already
// holds. Mockaroo execution and schema upload stay a separate explicit
// gate.
func dataLoadCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("data-load", flag.ContinueOnError)
	fs.SetOutput(errw)
	planPath := fs.String("plan", "", "datagen plan JSON produced by korix data-plan (required)")
	rowsPath := fs.String("rows", "", "generated rows JSON: {\"table\": [{\"col\": value, ...}], ...} (required)")
	dbPath := fs.String("db", "", "sqlite database file to load into (required)")
	confirm := fs.Bool("confirm-surrogate-keys", false, "operator confirms each integer PK is a surrogate key with no business meaning (required)")
	scratchOK := fs.Bool("confirm-scratch-target", false, "operator confirms --db is a scratch/disposable database created for synthetic data, not a live or private database (required)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *planPath == "" || *rowsPath == "" || *dbPath == "" {
		fmt.Fprintln(errw, "usage: korix data-load --plan plan.json --rows rows.json --db app.db --confirm-surrogate-keys --confirm-scratch-target")
		return 2
	}
	pb, err := os.ReadFile(*planPath)
	if err != nil {
		fmt.Fprintln(errw, "read plan:", err)
		return 2
	}
	var plan datagen.Plan
	if err := json.Unmarshal(pb, &plan); err != nil {
		fmt.Fprintln(errw, "parse plan:", err)
		return 2
	}
	rb, err := os.ReadFile(*rowsPath)
	if err != nil {
		fmt.Fprintln(errw, "read rows:", err)
		return 2
	}
	var rows datagen.RowSet
	if err := json.Unmarshal(rb, &rows); err != nil {
		fmt.Fprintln(errw, "parse rows:", err)
		return 2
	}
	for _, tp := range plan.Tables {
		if !identOK.MatchString(tp.Table) {
			fmt.Fprintf(errw, "unsafe table identifier %q; refusing\n", tp.Table)
			return 3
		}
		for _, f := range tp.Fields {
			if !identOK.MatchString(f.Name) {
				fmt.Fprintf(errw, "unsafe column identifier %q; refusing\n", f.Name)
				return 3
			}
		}
	}
	// Target identity: the loader never creates a database file. The target
	// must already exist (the app's own init created its schema); a missing
	// path means the operator pointed at the wrong place, and silently
	// creating a file would be an unrequested host mutation.
	abs, err := filepath.Abs(*dbPath)
	if err != nil {
		fmt.Fprintln(errw, "resolve db path:", err)
		return 2
	}
	// Path identity: resolve symlinks and operate on the real target only,
	// so the reported target is the file actually mutated and a swapped or
	// surprising link is visible rather than silently followed.
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		fmt.Fprintf(errw, "db target %s cannot be resolved (%v); the loader never creates databases, it only fills an existing schema\n", abs, err)
		return 3
	}
	st, err := os.Stat(real)
	if err != nil || !st.Mode().IsRegular() {
		fmt.Fprintf(errw, "db target %s is not an existing regular file; the loader never creates databases\n", real)
		return 3
	}
	if !*scratchOK {
		fmt.Fprintln(errw, "refusing without --confirm-scratch-target: COUNT(*)==0 is a consistency check, not a safety guarantee - an existing empty database can still be private or live. Confirm this exact file is a scratch/disposable target for synthetic data.")
		return 3
	}
	ls, err := datagen.ValidateLoad(plan, rows, *confirm)
	if err != nil {
		fmt.Fprintln(errw, "load refused:", err)
		return 3
	}
	if _, err := exec.LookPath("python3"); err != nil {
		fmt.Fprintln(errw, "python3 with sqlite3 is required on this machine to apply the load; not found:", err)
		return 3
	}
	payload, _ := json.Marshal(ls)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c", applyScript, real, string(payload))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(errw, "load failed: %v\n%s%s\n", err, stderr.String(), stdout.String())
		return 3
	}
	var res struct {
		Loaded bool           `json:"loaded"`
		Counts map[string]int `json:"counts"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &res); err != nil || !res.Loaded {
		fmt.Fprintf(errw, "load response invalid: %s\n", stdout.String())
		return 3
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"loaded": true,
		"db":     real,
		"counts": res.Counts,
		"note":   "applied inside one transaction after per-table empty_target re-check; content review of generated rows remains the operator's",
	})
	return 0
}
