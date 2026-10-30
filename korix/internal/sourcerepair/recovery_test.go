package sourcerepair

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func crashFixture(t *testing.T) (string, Plan) {
	t.Helper()
	r := t.TempDir()
	os.WriteFile(filepath.Join(r, "Dockerfile"), []byte("FROM scratch\nCOPY app.py /app.py\n"), 0600)
	os.WriteFile(filepath.Join(r, "app.py"), []byte("original"), 0600)
	p, e := Prepare(r, Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}})
	if e != nil {
		t.Fatal(e)
	}
	return r, p
}
func TestRecoveryClassifiesInterruptedSourceOperationsWithoutResuming(t *testing.T) {
	for _, stage := range []string{"snapshot", "edit_intent", "edited", "repair_build_intent", "repair_built", "repair_deploy_intent", "repair_deployed"} {
		t.Run(stage, func(t *testing.T) {
			r, p := crashFixture(t)
			d := t.TempDir()
			if e := Materialize(context.Background(), r, filepath.Join(d, "source-candidate"), p); e != nil {
				t.Fatal(e)
			}
			events := []Event{{Stage: "snapshot", SourceSHA256: p.SHA256}}
			if stage != "snapshot" {
				events = append(events, Event{Stage: "edit_intent"})
			}
			if stage != "snapshot" && stage != "edit_intent" {
				os.WriteFile(filepath.Join(d, "source-candidate/app.py"), []byte("repair"), 0600)
				now, _ := Prepare(filepath.Join(d, "source-candidate"), p.Config)
				events = append(events, Event{Stage: "edited", SourceSHA256: now.SHA256})
				if stage != "edited" {
					for _, v := range []Event{{Stage: "repair_build_intent", Sequence: 1, SourceSHA256: now.SHA256}, {Stage: "repair_built", Sequence: 1, SourceSHA256: now.SHA256, ImageID: "sha256:" + strings.Repeat("b", 64)}, {Stage: "repair_deploy_intent", Sequence: 1, SourceSHA256: now.SHA256, ImageID: "sha256:" + strings.Repeat("b", 64)}, {Stage: "repair_deployed", Sequence: 1, SourceSHA256: now.SHA256, ImageID: "sha256:" + strings.Repeat("b", 64)}} {
						events = append(events, v)
						if v.Stage == stage {
							break
						}
					}
				}
			}
			view, e := InspectRecovery(d, p, events)
			if e != nil || !view.JournalVerified || !view.CandidateVerified || !view.ImmutableInputsPassed || view.ResumeAllowed || !view.RuntimeReconciliationRequired {
				t.Fatal(view, e)
			}
			pending := stage != "snapshot" && stage != "edited" && stage != "repair_deployed"
			if (view.Pending != "") != pending {
				t.Fatal(view)
			}
			if stage == "repair_deployed" && view.Deployments != 1 {
				t.Fatal(view)
			}
			if stage == "snapshot" {
				os.WriteFile(filepath.Join(d, "source-candidate/Dockerfile"), []byte("changed"), 0600)
				v, e := InspectRecovery(d, p, events)
				if e != nil || v.ImmutableInputsPassed || v.CandidateVerified || v.State != "immutable_input_changed" {
					t.Fatal(v, e)
				}
			}
		})
	}
}
func TestSourceSnapshotKilledWriterNeverPublishesPartialCandidate(t *testing.T) {
	if os.Getenv("KORIX_CRASH_CHILD") == "yes" {
		r := os.Getenv("KORIX_CRASH_ROOT")
		d := os.Getenv("KORIX_CRASH_DEST")
		p, e := Prepare(r, Config{Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}})
		if e != nil {
			os.Exit(11)
		}
		_ = materialize(context.Background(), r, d, p, func(stage string) error {
			if stage == "copied" {
				os.WriteFile(os.Getenv("KORIX_CRASH_READY"), []byte("ready"), 0600)
				select {}
			}
			return nil
		})
		os.Exit(12)
	}
	r, p := crashFixture(t)
	d := t.TempDir()
	ready := filepath.Join(d, "ready")
	dest := filepath.Join(d, "source-candidate")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSourceSnapshotKilledWriterNeverPublishesPartialCandidate$")
	cmd.Env = append(os.Environ(), "KORIX_CRASH_CHILD=yes", "KORIX_CRASH_ROOT="+r, "KORIX_CRASH_DEST="+dest, "KORIX_CRASH_READY="+ready)
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e := os.Stat(ready); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e := cmd.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	cmd.Wait()
	if _, e := os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("partial candidate published")
	}
	view, e := InspectRecovery(d, p, nil)
	if e != nil || view.State != "interrupted_snapshot" || view.StagingDirectories != 1 || view.ResumeAllowed {
		t.Fatal(view, e)
	}
	if e = Materialize(context.Background(), r, dest, p); e != nil {
		t.Fatal(e)
	}
	now, e := Prepare(dest, p.Config)
	if e != nil || now.SHA256 != p.SHA256 {
		t.Fatal(now, e)
	}
	b, _ := json.Marshal(view)
	if strings.Contains(string(b), "original") {
		t.Fatal(string(b))
	}
}

func TestRecoveryRefusesReorderedReceiptsAndTracksOrdinaryBuildAbort(t *testing.T) {
	r, p := crashFixture(t)
	d := t.TempDir()
	if e := Materialize(context.Background(), r, filepath.Join(d, "source-candidate"), p); e != nil {
		t.Fatal(e)
	}
	snap := Event{Stage: "snapshot", SourceSHA256: p.SHA256}
	intent := Event{Stage: "repair_build_intent", Sequence: 1, SourceSHA256: p.SHA256}
	abort := Event{Stage: "repair_build_aborted", Sequence: 1, SourceSHA256: p.SHA256}
	view, e := InspectRecovery(d, p, []Event{snap, intent, abort})
	if e != nil || view.Pending != "" || !view.CandidateVerified || view.Deployments != 0 {
		t.Fatal(view, e)
	}
	for _, events := range [][]Event{{intent}, {snap, snap}, {snap, {Stage: "repair_deployed", Sequence: 1, SourceSHA256: p.SHA256, ImageID: "sha256:" + strings.Repeat("b", 64)}}, {snap, {Stage: "edited", SourceSHA256: p.SHA256}}, {snap, {Stage: "repair_build_intent", Sequence: 2, SourceSHA256: p.SHA256}}, {snap, {Stage: "repair_build_aborted", Sequence: 1, SourceSHA256: p.SHA256}}, {snap, intent, {Stage: "repair_built", Sequence: 1, SourceSHA256: p.SHA256, ImageID: "tag:not-id"}}} {
		if _, e = InspectRecovery(d, p, events); e == nil {
			t.Fatal("unordered source evidence accepted", events)
		}
	}
	os.WriteFile(filepath.Join(d, "source-candidate/app.py"), []byte("unreceipted edit"), 0600)
	view, e = InspectRecovery(d, p, []Event{snap})
	if e != nil || view.CandidateVerified || view.State != "candidate_changed_without_receipt" {
		t.Fatal(view, e)
	}
}
func TestRecoverySnapshotCancellationDoesNotPublishOrOverwrite(t *testing.T) {
	r, p := crashFixture(t)
	d := t.TempDir()
	dest := filepath.Join(d, "source-candidate")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := Materialize(ctx, r, dest, p); e == nil {
		t.Fatal("cancel accepted")
	}
	if _, e := os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("cancelled candidate published")
	}
	if e := Materialize(context.Background(), r, dest, p); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(dest, "app.py"), []byte("retained work"), 0600)
	if e := Materialize(context.Background(), r, dest, p); e == nil {
		t.Fatal("retained candidate overwritten")
	}
	v, _ := os.ReadFile(filepath.Join(dest, "app.py"))
	if string(v) != "retained work" {
		t.Fatal("lost work")
	}
}
