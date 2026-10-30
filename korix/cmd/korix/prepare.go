package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/application"
	"io"
)

func prepareCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("prepare", flag.ContinueOnError)
	fs.SetOutput(errw)
	p := application.DefaultScanPolicy()
	entries := fs.Int("max-entries", p.MaxEntries, "operator scan entry budget")
	bytes := fs.Int64("max-metadata-bytes", p.MaxMetadataBytes, "operator metadata read budget")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: korix prepare <project directory>")
		return 2
	}
	d, e := application.Discover(context.Background(), fs.Arg(0), application.ScanPolicy{MaxEntries: *entries, MaxMetadataBytes: *bytes})
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e = enc.Encode(d); e != nil {
		return 3
	}
	if !d.Complete {
		return 3
	}
	return 0
}
