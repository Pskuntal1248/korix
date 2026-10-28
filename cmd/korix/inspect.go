package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"io"
	"os"
	"path/filepath"
)

// inspectCmd reopens one private local output directory without Docker/model
// activity. Raw trajectory is returned only on explicit --private-trajectory.
func inspectCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("inspect-run", flag.ContinueOnError)
	fs.SetOutput(errw)
	dir := fs.String("out", "", "existing run output directory")
	private := fs.Bool("private-trajectory", false, "include unredacted local trajectory (may contain private app/model data)")
	if e := fs.Parse(args); e != nil {
		return 2
	}
	if *dir == "" || fs.NArg() != 0 {
		fmt.Fprintln(errw, "usage: korix inspect-run --out DIR [--private-trajectory]")
		return 2
	}
	st, e := os.Lstat(*dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(errw, "run output must be a real local directory")
		return 2
	}
	root, e := os.OpenRoot(*dir)
	if e != nil {
		fmt.Fprintln(errw, "cannot open run output")
		return 3
	}
	defer root.Close()
	names := []string{"result.json", "incident-manifest.json", "data-seed.json", "model-usage.json", "application-plan.json", "runtime-images.json", "run-contract.json", "agent-context-private.json"}
	if !*private {
		names = names[:7]
	}
	response := map[string]any{"api_version": "korix/run-inspection-v1alpha1", "private_trajectory_included": *private}
	missing := []string{}
	read := func(name string) ([]byte, error) {
		st, e := root.Lstat(name)
		if e != nil {
			return nil, e
		}
		if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("artifact must be regular file")
		}
		if st.Size() > 16<<20 {
			return nil, errors.New("artifact exceeds16MiB")
		}
		f, e := root.Open(name)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, (16<<20)+1))
	}
	names = append(names, "runtime-owner.json")
	found := false
	for _, name := range names {
		b, e := read(name)
		if os.IsNotExist(e) {
			missing = append(missing, name)
			continue
		}
		if e != nil || !json.Valid(b) {
			fmt.Fprintln(errw, "invalid or unreadable artifact:", name)
			return 3
		}
		response[name] = json.RawMessage(b)
		found = true
	}
	for _, name := range []string{"fresh-write-receipts.jsonl", "fresh-work.jsonl", "postgres-lock.jsonl", "source-repair.jsonl", "runtime-recovery.jsonl", "ledger.jsonl", "tool-actions.jsonl", "acknowledged-work.jsonl", "sqlite-recovery.jsonl", "acknowledged-replay.jsonl", "trajectory-private.jsonl"} {
		b, e := read(name)
		if os.IsNotExist(e) {
			missing = append(missing, name)
			continue
		}
		if e != nil {
			fmt.Fprintln(errw, "unreadable artifact:", name)
			return 3
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 4096), 1<<20)
		rows := []json.RawMessage{}
		for sc.Scan() {
			if !json.Valid(sc.Bytes()) {
				fmt.Fprintln(errw, "invalid journal row:", name)
				return 3
			}
			rows = append(rows, append(json.RawMessage(nil), sc.Bytes()...))
		}
		if sc.Err() != nil {
			fmt.Fprintln(errw, "journal row exceeds bound:", name)
			return 3
		}
		found = true
		if name != "trajectory-private.jsonl" || *private {
			response[name] = rows
		} else {
			response["private_trajectory_rows"] = len(rows)
		}
	}
	if !found {
		fmt.Fprintln(errw, "no recorded run evidence in", filepath.Clean(*dir))
		return 3
	}
	if raw, ok := response["run-contract.json"].(json.RawMessage); ok {
		var contract struct {
			Fresh *struct {
				Rows   int    `json:"rows"`
				SHA256 string `json:"sha256"`
			} `json:"fresh"`
			Source       *sourcerepair.Plan `json:"source"`
			Acknowledged *struct {
				Rows   int    `json:"rows"`
				SHA256 string `json:"sha256"`
			} `json:"acknowledged"`
		}
		if json.Unmarshal(raw, &contract) != nil {
			fmt.Fprintln(errw, "invalid run contract")
			return 3
		}
		if contract.Acknowledged != nil {
			var events []ackwork.Event
			if rows, ok := response["acknowledged-work.jsonl"].([]json.RawMessage); ok {
				for _, raw := range rows {
					var v ackwork.Event
					if json.Unmarshal(raw, &v) != nil {
						fmt.Fprintln(errw, "invalid acknowledged recovery journal")
						return 3
					}
					events = append(events, v)
				}
			}
			view, e := ackwork.InspectRecovery(contract.Acknowledged.Rows, contract.Acknowledged.SHA256, events)
			if e != nil {
				fmt.Fprintln(errw, "acknowledged recovery evidence unverified:", e)
				return 3
			}
			response["acknowledged_recovery"] = view
		}
		if contract.Fresh != nil {
			events := []ackwork.Event{}
			if rows, ok := response["fresh-write-receipts.jsonl"].([]json.RawMessage); ok {
				for _, raw := range rows {
					var ev ackwork.Event
					if json.Unmarshal(raw, &ev) != nil {
						return 3
					}
					events = append(events, ev)
				}
			}
			view, e := ackwork.InspectRecovery(contract.Fresh.Rows, contract.Fresh.SHA256, events)
			if e != nil {
				fmt.Fprintln(errw, "fresh recovery unverified:", e)
				return 3
			}
			response["fresh_recovery"] = view
		}
		if contract.Source != nil {
			var events []sourcerepair.Event
			if rows, ok := response["source-repair.jsonl"].([]json.RawMessage); ok {
				for _, row := range rows {
					var v sourcerepair.Event
					if json.Unmarshal(row, &v) != nil {
						fmt.Fprintln(errw, "invalid source recovery journal")
						return 3
					}
					events = append(events, v)
				}
			}
			view, e := sourcerepair.InspectRecovery(*dir, *contract.Source, events)
			if e != nil {
				fmt.Fprintln(errw, "source recovery evidence unverified:", e)
				return 3
			}
			response["source_recovery"] = view
		}
	}
	response["missing_artifacts"] = missing
	response["caveat"] = "Recorded evidence, not a new runtime verification. Missing result or cleanup evidence does not imply success. Private trajectory is untrusted app/model content, not safe to share."
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e = enc.Encode(response); e != nil {
		return 3
	}
	return 0
}
