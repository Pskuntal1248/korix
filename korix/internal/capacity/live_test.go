package capacity

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDesktopLiveProbeAdmissionKeepsUnknownDiskAndPressure(t *testing.T) {
	var calls [][]string
	h := ProbeLiveWith(context.Background(), Host{OS: "darwin", MemoryAvailableMiB: -1}, func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, args)
		if args[0] == "info" {
			return []byte(`{"ServerVersion":"28.3.2","OSType":"linux","OperatingSystem":"Docker Desktop","MemTotal":4110417920,"NCPU":8,"DockerRootDir":"/var/lib/docker"}`), nil
		}
		return []byte("{\"MemUsage\":\"128MiB / 3.828GiB\"}\n"), nil
	})
	want := [][]string{{"info", "--format", LiveInfoFormat}, {"stats", "--no-stream", "--format", "{{json .}}"}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("unexpected commands %v", calls)
	}
	if h.Docker == nil || !h.Docker.DesktopVM || h.Docker.InUseMiB != 128 || h.Docker.DataRootFreeMiB != -1 {
		t.Fatalf("bad probe %+v", h)
	}
	d, e := AdmitMeasurement(h, Envelope{MemoryMiB: 1024, DiskMiB: 2048})
	if e != nil {
		t.Fatal(e)
	}
	if d.Fit || len(d.Inconclusive) != 2 || !strings.Contains(strings.Join(d.Inconclusive, " "), "Docker Desktop VM disk") {
		t.Fatalf("unknowns must block: %+v", d)
	}
}
func TestLiveProbeErrorsNeverFabricateAvailableCapacity(t *testing.T) {
	for _, where := range []string{"info", "stats"} {
		t.Run(where, func(t *testing.T) {
			h := ProbeLiveWith(context.Background(), Host{}, func(_ context.Context, args ...string) ([]byte, error) {
				if args[0] == where {
					return nil, errors.New("unavailable")
				}
				return []byte(`{"ServerVersion":"28.3.2","OSType":"linux","MemTotal":4110417920,"NCPU":8}`), nil
			})
			if where == "info" && h.Docker != nil {
				t.Fatal("unreachable daemon must stay nil")
			}
			if where == "stats" && (h.Docker == nil || h.Docker.InUseMiB != -1) {
				t.Fatal("failed usage must stay unknown")
			}
			d, _ := AdmitMeasurement(h, Envelope{MemoryMiB: 1024, DiskMiB: 2048})
			if d.Fit {
				t.Fatal("unknown cannot fit")
			}
		})
	}
}
