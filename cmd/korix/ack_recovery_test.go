package main

import (
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/ackwork"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The child exits only by actual process kill after its synced intent.
func TestKilledAcknowledgedWriterReopensAsUnknownNeverRetry(t *testing.T) {
	if dir := os.Getenv("KORIX_ACK_RECOVERY_CHILD"); dir != "" {
		if e := appendAckEvidence(filepath.Join(dir, "acknowledged-work.jsonl"), ackwork.Event{Sequence: 1, State: "intent", RequestSHA256: strings.Repeat("a", 64), Wall: time.Now().UTC().Format(time.RFC3339Nano)}); e != nil {
			os.Exit(3)
		}
		if e := os.WriteFile(filepath.Join(dir, "ready"), []byte("ready"), 0600); e != nil {
			os.Exit(4)
		}
		for {
			time.Sleep(time.Second)
		}
	}
	dir := t.TempDir()
	contract := `{"acknowledged":{"rows":2,"sha256":"` + strings.Repeat("b", 64) + `"}}`
	os.WriteFile(filepath.Join(dir, "run-contract.json"), []byte(contract), 0600)
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilledAcknowledgedWriterReopensAsUnknownNeverRetry$")
	cmd.Env = append(os.Environ(), "KORIX_ACK_RECOVERY_CHILD="+dir)
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e := os.Stat(filepath.Join(dir, "ready")); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not sync intent")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cmd.Process.Kill()
	cmd.Wait()
	before, e := os.ReadFile(filepath.Join(dir, "acknowledged-work.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	code, text, se := do("inspect-run", "--out", dir)
	if code != 0 {
		t.Fatal(code, text, se)
	}
	var response struct {
		Recovery ackwork.Recovery `json:"acknowledged_recovery"`
	}
	if e = json.Unmarshal([]byte(text), &response); e != nil {
		t.Fatal(e)
	}
	r := response.Recovery
	if r.State != "request_outcome_uncertain" || !r.JournalVerified || !r.OutcomeUncertain || r.PendingSequence != 1 || r.Acknowledged != 0 || r.BackingDataVerified || r.RetryAllowed || r.ResumeAllowed {
		t.Fatal(r)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "acknowledged-work.jsonl"))
	if string(before) != string(after) {
		t.Fatal("inspection changed receipts")
	}
	if _, e = os.Stat(filepath.Join(dir, "result.json")); !os.IsNotExist(e) {
		t.Fatal("inspection fabricated result")
	}
	// Syntactically valid forged/reordered receipts do not become completed history.
	os.WriteFile(filepath.Join(dir, "acknowledged-work.jsonl"), []byte(strings.Replace(string(before), `"intent"`, `"acknowledged"`, 1)), 0600)
	if code, _, _ := do("inspect-run", "--out", dir); code != 3 {
		t.Fatal("orphan ACK accepted")
	}
}
