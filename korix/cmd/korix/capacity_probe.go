package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/capacity"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"io"
	"os"
	"time"
)

func capacityProbeCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("capacity-probe", flag.ContinueOnError)
	fs.SetOutput(errw)
	image := fs.String("local-image-id", "", "already-local immutable df-capable image SHA256")
	dest := fs.String("out", "", "new private disk-observation JSON path")
	approved := fs.Bool("confirm-readonly-helper", false, "explicitly permit bounded no-pull read-only daemon-root helper plus cleanup")
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if !*approved || *image == "" || *dest == "" {
		fmt.Fprintln(errw, "requires --confirm-readonly-helper --local-image-id sha256:... --out NEWFILE; no helper ran")
		return 2
	}
	f, e := os.OpenFile(*dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	defer f.Close()
	// Reserve the artifact path before effects; failure leaves an invalid artifact,
	// never a valid observation and never an automatic retry.
	h := capacity.ProbeLive()
	if h.Docker == nil || h.Docker.DaemonID == "" {
		fmt.Fprintln(errw, "Docker daemon unavailable")
		return 3
	}
	name := fmt.Sprintf("korix-capacity-%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	free, e := capacity.ObserveDisk(ctx, func(c context.Context, a ...string) ([]byte, error) {
		s, e := dockercli.OSResourceRead(c, a...)
		return []byte(s), e
	}, *image, h.Docker.DataRoot, name)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	v := capacity.DiskEvidence{Version: "korix/disk-observation-v1", ObservedAt: time.Now().UTC(), Host: capacity.Fingerprint(h), FreeMiB: free, ImageID: *image, CleanupVerified: true}
	if json.NewEncoder(f).Encode(v) != nil {
		return 3
	}
	fmt.Fprintln(out, "disk observation saved; fresh for60seconds, observed free space only, not a quota/reservation")
	return 0
}
