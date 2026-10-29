package capacity

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"time"
)

type DiskEvidence struct {
	Version         string          `json:"version"`
	ObservedAt      time.Time       `json:"observed_at"`
	Host            HostFingerprint `json:"host"`
	FreeMiB         int64           `json:"free_mib"`
	ImageID         string          `json:"image_id"`
	CleanupVerified bool            `json:"cleanup_verified"`
}

func Fingerprint(h Host) HostFingerprint {
	f := HostFingerprint{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, DockerDaemon: h.Docker != nil}
	if h.Docker != nil {
		d := h.Docker
		f.DaemonID = d.DaemonID
		f.MemTotalMiB = d.MemoryMiB
		f.DesktopVM = d.DesktopVM
		f.ServerVersion = d.ServerVersion
		f.OSType = d.OSType
		f.DataRoot = d.DataRoot
	}
	return f
}

// BindDiskEvidence accepts only a recently observed local capability artifact
// from the same daemon identity. This is evidence, not a reservation or an
// authentication mechanism. The operator must keep the file private/unmodified.
func BindDiskEvidence(h Host, e DiskEvidence, now time.Time) (Host, error) {
	if e.Version != "korix/disk-observation-v1" || !e.CleanupVerified || e.FreeMiB < 0 || !pinnedImage.MatchString(e.ImageID) {
		return h, errors.New("invalid disk observation")
	}
	age := now.Sub(e.ObservedAt)
	if age < 0 || age > 60*time.Second {
		return h, errors.New("disk observation stale; explicit capability probe required within60seconds")
	}
	if e.Host != Fingerprint(h) || h.Docker == nil || h.Docker.DaemonID == "" {
		return h, errors.New("disk observation belongs to a different daemon/host")
	}
	copied := *h.Docker
	copied.DataRootFreeMiB = e.FreeMiB
	h.Docker = &copied
	return h, nil
}
func ReadDiskEvidence(h Host, path string) (Host, error) {
	b, e := os.ReadFile(path)
	if e != nil || len(b) > 8192 {
		return h, errors.New("disk observation unavailable/oversized")
	}
	var v DiskEvidence
	if json.Unmarshal(b, &v) != nil {
		return h, errors.New("disk observation malformed")
	}
	return BindDiskEvidence(h, v, time.Now())
}

// AdmitExclusiveMeasurement resolves only the named pressure assumption under
// explicit exclusivity and runtime app caps. Unknown usage/disk remain unknown.
func AdmitExclusiveMeasurement(h Host, e Envelope, exclusive bool) (Decision, error) {
	d, err := AdmitMeasurement(h, e)
	if err != nil {
		return d, err
	}
	if exclusive && h.Docker != nil && h.Docker.InUseMiB >= 0 {
		kept := []string{}
		for _, s := range d.Inconclusive {
			if !strings.Contains(s, "pressure") {
				kept = append(kept, s)
			}
		}
		d.Inconclusive = kept
		d.Fit = len(d.Shortfalls) == 0 && len(d.Inconclusive) == 0
		d.Evidence = append(d.Evidence, "explicit exclusive measurement; app runtime memory capped; free disk observed, not reserved; build/pull overhead not hard-capped")
	}
	return d, nil
}
