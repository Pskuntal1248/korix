package capacity

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDiskProbePlanIsExplicitNoPullAndReadOnly(t *testing.T) {
	run, clean, e := DiskProbePlan("sha256:"+strings.Repeat("a", 64), "/var/lib/docker", "korix-capacity-test")
	if e != nil {
		t.Fatal(e)
	}
	s := strings.Join(run, " ")
	for _, v := range []string{"--pull=never", "--network=none", "--read-only", "--memory=32m", "--pids-limit=16", "dst=/probe,readonly", "--entrypoint df"} {
		if !strings.Contains(s, v) {
			t.Fatal(v)
		}
	}
	if strings.Contains(s, "--privileged") || strings.Contains(s, "docker.sock") || len(clean) != 3 {
		t.Fatal("unsafe probe")
	}
	free, e := ParseDiskProbe("Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 9999999 1111 8388608 1% /probe\n")
	if e != nil || free != 8192 {
		t.Fatalf("%d %v", free, e)
	}
}
func TestDiskProbeUnknownDoesNotBecomeCapacity(t *testing.T) {
	if _, _, e := DiskProbePlan("alpine:latest", "/var/lib/docker", "korix-capacity-x"); e == nil {
		t.Fatal("tag not pinned")
	}
	for _, s := range []string{"", "df: not supported", "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda 5 2 nope 1% /probe"} {
		if n, e := ParseDiskProbe(s); e == nil || n != -1 {
			t.Fatal("unknown must remain unknown")
		}
	}
}
func TestDiskProbeTimeoutStillCleansAndVerifiesAbsence(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	var calls []string
	_, err := ObserveDisk(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, args[0])
		switch args[0] {
		case "image":
			return []byte(id), nil
		case "run":
			return nil, errors.New("timeout")
		default:
			return nil, nil
		}
	}, id, "/var/lib/docker", "korix-capacity-test")
	if err == nil || strings.Join(calls, ",") != "ps,image,run,rm,ps" {
		t.Fatalf("cleanup route %v %v", calls, err)
	}
}
func TestDiskProbeCleanupFailureInvalidatesObservedFreeSpace(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	n, err := ObserveDisk(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "image":
			return []byte(id), nil
		case "run":
			return []byte("Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 9999999 1111 8388608 1% /probe"), nil
		case "rm":
			return nil, errors.New("cleanup failure")
		default:
			return nil, nil
		}
	}, id, "/var/lib/docker", "korix-capacity-test")
	if err == nil || n != -1 {
		t.Fatal("unverified cleanup cannot count as fit")
	}
}
