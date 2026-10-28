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
	"syscall"
	"time"

	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/runrecovery"
)

var recoveryExec dockercli.Exec = dockercli.OSExec

// lockRun protects CLI runs and manual reconciliation on the same output.
func lockRun(dir string) (func(), error) {
	p := filepath.Join(dir, ".runtime.lock")
	if st, e := os.Lstat(p); e == nil {
		if !st.Mode().IsRegular() {
			return nil, errors.New("unsafe runtime lock")
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, errors.New("run output already active or being reconciled")
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }, nil
}
func recordOwner(dir, id string) error {
	for _, name := range []string{"ledger.jsonl", "result.json", "runtime-recovery.jsonl"} {
		if _, e := os.Lstat(filepath.Join(dir, name)); e == nil {
			return errors.New("output contains prior evidence; use a fresh output directory")
		} else if !os.IsNotExist(e) {
			return e
		}
	}
	b, e := json.Marshal(runrecovery.Owner{APIVersion: runrecovery.Version, RunID: id})
	if e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(dir, "runtime-owner.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return errors.New("output already records a run; use a fresh output directory")
	}
	defer f.Close()
	if _, e = f.Write(append(b, '\n')); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func reapCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("recover-run", flag.ContinueOnError)
	fs.SetOutput(errw)
	dir := fs.String("out", "", "recorded local run output")
	confirm := fs.String("confirm", "", "exact current plan digest to apply")
	deleteData := fs.Bool("delete-data", false, "explicitly delete selected run volumes; irreversible")
	if fs.Parse(args) != nil {
		return 2
	}
	if *dir == "" || fs.NArg() != 0 {
		return 2
	}
	st, e := os.Lstat(*dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(errw, "real run output directory required")
		return 3
	}
	unlock, e := lockRun(*dir)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	defer unlock()
	root, e := os.OpenRoot(*dir)
	if e != nil {
		return 3
	}
	defer root.Close()
	st, e = root.Lstat("runtime-owner.json")
	if e != nil || !st.Mode().IsRegular() || st.Size() > 4096 {
		fmt.Fprintln(errw, "recorded runtime owner missing or unsafe")
		return 3
	}
	f, e := root.Open("runtime-owner.json")
	if e != nil {
		return 3
	}
	defer f.Close()
	var owner runrecovery.Owner
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if d.Decode(&owner) != nil {
		return 3
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return 3
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var p runrecovery.Plan
	if *confirm == "" {
		p, e = runrecovery.Discover(ctx, recoveryExec, owner, *deleteData)
	} else {
		jp := filepath.Join(*dir, "runtime-recovery.jsonl")
		if st, e := os.Lstat(jp); e == nil && !st.Mode().IsRegular() {
			return 3
		}
		journal, e2 := os.OpenFile(filepath.Join(*dir, "runtime-recovery.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
		if e2 != nil {
			return 3
		}
		defer journal.Close()
		if journal.Chmod(0600) != nil {
			return 3
		}
		p, e = runrecovery.Apply(ctx, recoveryExec, owner, *deleteData, *confirm, func(ev runrecovery.Event) error {
			b, e := json.Marshal(struct {
				runrecovery.Event
				At time.Time `json:"at"`
			}{ev, time.Now().UTC()})
			if e != nil {
				return e
			}
			if _, e = journal.Write(append(b, '\n')); e != nil {
				return e
			}
			return journal.Sync()
		})
	}
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	response := map[string]any{"plan": p, "applied": *confirm != "", "caveat": "Current selected runtime inventory only. Does not resume, regrade, rewrite original results or prove prior cleanup/data correctness. Images/build caches retained. Volumes retained unless --delete-data confirmed. Local labels/evidence are not tamper-proof; no global daemon concurrency guarantee."}
	if json.NewEncoder(out).Encode(response) != nil {
		return 3
	}
	return 0
}
