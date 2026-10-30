package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/admission"
	"io"
)

// admit checks a caller-authored scenario for an owned app; it is not automatic
// inference of the app's business checks or arbitrary Compose execution.
func admitCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("admit", flag.ContinueOnError)
	fs.SetOutput(errw)
	root := fs.String("project", ".", "trusted local project")
	policy := fs.String("runtime-policy", "", "operator graph policy")
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix admit --project DIR [--runtime-policy FILE] scenario.yaml")
		return 2
	}
	s, ok := load(fs.Arg(0), errw)
	if !ok {
		return 1
	}
	p, e := admission.Compile(s, *root, *policy)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e = enc.Encode(p); e != nil {
		return 3
	}
	return 0
}
