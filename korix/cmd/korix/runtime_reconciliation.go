package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/runrecovery"
	"io"
	"os"
)

func inspectAPIRuntime(ctx context.Context, id, dir string) (execution.RuntimeInventory, error) {
	var out execution.RuntimeInventory
	unlock, e := lockRun(dir)
	if e != nil {
		return out, e
	}
	defer unlock()
	root, e := os.OpenRoot(dir)
	if e != nil {
		return out, e
	}
	defer root.Close()
	st, e := root.Lstat("runtime-owner.json")
	if e != nil || !st.Mode().IsRegular() || st.Size() > 4096 {
		return out, errors.New("runtime owner unavailable")
	}
	f, e := root.Open("runtime-owner.json")
	if e != nil {
		return out, e
	}
	defer f.Close()
	var owner runrecovery.Owner
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	var extra any
	if d.Decode(&owner) != nil || d.Decode(&extra) != io.EOF || owner.RunID != id {
		return out, errors.New("runtime owner binding mismatch")
	}
	p, e := runrecovery.Discover(ctx, recoveryExec, owner, false)
	if e != nil {
		return out, e
	}
	out.Digest = p.SHA256
	for _, r := range p.Resources {
		switch r.Kind {
		case "container":
			out.Containers++
		case "network":
			out.Networks++
		case "volume":
			out.RetainedVolumes++
		}
	}
	return out, nil
}
