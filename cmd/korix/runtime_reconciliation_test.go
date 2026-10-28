package main

import (
	"context"
	"encoding/json"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKilledAPIControllerExplicitRuntimeReconciliationAllowsFreshRun(t *testing.T) {
	if history := os.Getenv("KORIX_RUNTIME_CLEAR_CHILD"); history != "" {
		st, e := runstore.Open(history)
		if e != nil {
			os.Exit(3)
		}
		defer st.Close()
		svc, e := execution.New(st)
		if e != nil {
			os.Exit(4)
		}
		_, e = svc.Start("owned-test", "old-key", func(ctx context.Context, id, dir string, _ execution.Emit) (json.RawMessage, error) {
			unlock, e := lockRun(dir)
			if e != nil {
				os.Exit(5)
			}
			defer unlock()
			if recordOwner(dir, id) != nil {
				os.Exit(6)
			}
			os.WriteFile(filepath.Join(history, "ready"), []byte(id), 0600)
			for {
				time.Sleep(time.Second)
			}
		})
		if e != nil {
			os.Exit(7)
		}
		for {
			time.Sleep(time.Second)
		}
	}
	history := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilledAPIControllerExplicitRuntimeReconciliationAllowsFreshRun$")
	cmd.Env = append(os.Environ(), "KORIX_RUNTIME_CLEAR_CHILD="+history)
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
	var id string
	for {
		b, e := os.ReadFile(filepath.Join(history, "ready"))
		if e == nil {
			id = string(b)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("controller not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, e := inspectAPIRuntime(context.Background(), id, filepath.Join(history, id)); e == nil {
		t.Fatal("live output lock ignored")
	}
	cmd.Process.Kill()
	cmd.Wait()
	st, e := runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	svc, e := execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	svc.InspectRuntime = inspectAPIRuntime
	old := recoveryExec
	defer func() { recoveryExec = old }()
	alive := false
	unavailable := false
	containerID := strings.Repeat("a", 64)
	recoveryExec = func(_ context.Context, a ...string) (string, error) {
		if unavailable {
			return "", os.ErrPermission
		}
		if a[0] == "ps" && alive {
			return containerID, nil
		}
		if len(a) > 1 && a[1] == "inspect" {
			return `{"ID":"` + containerID + `","Name":"korix-app-` + id + `","Labels":{"korix.run":"` + id + `","korix.managed":"true","korix.role":"app"}}`, nil
		}
		return "", nil
	}
	api := testRuntimeAPI(svc)
	request := func(method, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:8080/v1/runs/"+id+"/runtime-reconciliation", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	fn := func(_ context.Context, _ string, _ string, emit execution.Emit) (json.RawMessage, error) {
		emit("phase.ended", map[string]string{"phase": "teardown", "status": "ok"})
		return json.RawMessage(`{"passed":true,"scored":true}`), nil
	}
	if _, e = svc.Start("fresh", "new-key", fn); e != execution.ErrBusy {
		t.Fatal("unreviewed interrupted run allowed", e)
	}
	w := request("GET", "")
	var view struct {
		Inventory execution.RuntimeInventory `json:"inventory"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	confirm := view.Inventory.Digest
	alive = true
	if w = request("POST", `{"confirm_digest":"`+confirm+`"}`); w.Code != 409 {
		t.Fatal("stale absence allowed", w.Code)
	}
	alive = false
	if w = request("POST", `{"confirm_digest":"`+confirm+`"}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	original, e := st.Get(id)
	if e != nil || original.State != "interrupted" || original.Cleanup != "unknown" || len(original.Result) != 0 || original.RuntimeReconciliation == nil {
		t.Fatal(original, e)
	}
	// A later reappearance or unavailable daemon blocks even after confirmation.
	alive = true
	if _, e = svc.Start("fresh", "new-key", fn); e != execution.ErrBusy {
		t.Fatal("reappeared runtime allowed", e)
	}
	alive = false
	unavailable = true
	if _, e = svc.Start("fresh", "new-key", fn); e != execution.ErrBusy {
		t.Fatal("unknown runtime allowed", e)
	}
	unavailable = false
	fresh, e := svc.Start("fresh", "new-key", fn)
	if e != nil || fresh.ID == id {
		t.Fatal(fresh, e)
	}
	svc.Wait(context.Background())
	same, e := svc.Start("owned-test", "old-key", fn)
	if e != nil || same.ID != id || same.State != "interrupted" {
		t.Fatal("old attempt retried", same, e)
	}
	st.Close()
	st, e = runstore.Open(history)
	if e != nil {
		t.Fatal(e)
	}
	svc, e = execution.New(st)
	if e != nil {
		t.Fatal(e)
	}
	svc.InspectRuntime = inspectAPIRuntime
	defer st.Close()
	original, e = st.Get(id)
	if e != nil || original.RuntimeReconciliation == nil || original.Cleanup != "unknown" {
		t.Fatal("reconciliation not durable", original, e)
	}
}

func testRuntimeAPI(svc *execution.Service) *localapi.Server {
	return &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
}
