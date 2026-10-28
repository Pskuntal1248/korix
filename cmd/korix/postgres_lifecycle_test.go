package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/gateway"
	"github.com/Pskuntal1248/korix/internal/graphbackend"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/onboarding"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"go.yaml.in/yaml/v3"
	"io"
)

// Actual PostgreSQL server + Python HTTP app + Python/LangGraph agent and direct oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativePostgresAPIOnboardRunAndReopen(t *testing.T) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "test/multiservice/postgres-scenario.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := scenario.Parse(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	bin := os.Getenv("KORIX_NATIVE_POSTGRES")
	if bin == "" {
		t.Skip("explicit PostgreSQL binaries required")
	}
	pgRoot := t.TempDir()
	data := filepath.Join(pgRoot, "data")
	sock := filepath.Join(pgRoot, "sock")
	os.Mkdir(sock, 0700)
	pgRun := func(args ...string) string {
		t.Helper()
		out, e := exec.Command(filepath.Join(bin, args[0]), args[1:]...).CombinedOutput()
		if e != nil {
			t.Fatalf("%s: %s %v", args[0], out, e)
		}
		return string(out)
	}
	pgStart := func() {
		pgRun("pg_ctl", "-D", data, "-l", filepath.Join(pgRoot, "server.log"), "-o", "-h '' -k "+sock, "-w", "start")
	}
	pgStop := func() { exec.Command(filepath.Join(bin, "pg_ctl"), "-D", data, "-m", "immediate", "-w", "stop").Run() }
	defer pgStop()
	sqlExec := func(c context.Context, sql string) (string, error) {
		cmd := exec.CommandContext(c, filepath.Join(bin, "psql"), "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", sock, "-U", "postgres", "-d", "postgres")
		cmd.Stdin = strings.NewReader(sql)
		out, e := cmd.CombinedOutput()
		return string(out), e
	}
	var apiProcess *exec.Cmd
	var apiEnv, volume string
	stopAPI := func() {
		if apiProcess != nil {
			apiProcess.Process.Kill()
			apiProcess.Wait()
			apiProcess = nil
		}
	}
	defer stopAPI()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	apiPort := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	apiURL := "127.0.0.1:" + apiPort
	startAPI := func() {
		stopAPI()
		apiProcess = exec.Command(python, filepath.Join(root, "test/multiservice/postgres-api/app.py"))
		apiProcess.Env = []string{"PATH=" + os.Getenv("PATH"), "TEST_BIND=127.0.0.1", "TEST_PORT=" + apiPort, "TEST_PSQL=" + filepath.Join(bin, "psql"), "DB_HOST=" + sock, "RECORDS_MODE=" + apiEnv, "PYTHONDONTWRITEBYTECODE=1"}
		if e := apiProcess.Start(); e != nil {
			t.Fatal(e)
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			c, e := net.DialTimeout("tcp", apiURL, 20*time.Millisecond)
			if e == nil {
				c.Close()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("API not listening")
	}
	oldFactory := newGraphAgentBackend
	defer func() { newGraphAgentBackend = oldFactory }()
	newGraphAgentBackend = func(runID, project string, p application.Policy) *graphbackend.Backend {
		b := graphbackend.NewOS(runID, project, p)
		b.ResourceReader = nil
		b.Exec = func(c context.Context, a ...string) (string, error) {
			line := strings.Join(a, " ")
			switch a[0] {
			case "container", "image":
				if a[1] != "inspect" {
					return "", nil
				}
				if a[3] == "{{json .Mounts}}" {
					return fmt.Sprintf(`[{"Type":"volume","Name":%q,"Destination":"/var/lib/postgresql/data","RW":true}]`, "korix-"+runID+"-records"), nil
				}
				if a[3] == dockercli.InvariantFormat {
					return `{"image":"sha256:` + strings.Repeat("b", 64) + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
				}
				return "sha256:" + strings.Repeat("b", 64), nil
			case "volume":
				if a[1] == "ls" || a[1] == "rm" {
					return "", nil
				}
				if a[1] == "create" {
					volume = a[len(a)-1]
					return volume, nil
				}
				return fmt.Sprintf(`[{"Name":%q,"Labels":{"korix.run":%q,"korix.managed":"true"}}]`, volume, runID), nil
			case "port":
				return apiURL, nil
			case "inspect":
				return fmt.Sprintf(`[{"State":{"Running":true},"Config":{"Env":[%q]}}]`, "RECORDS_MODE="+apiEnv), nil
			case "exec":
				if a[1] == "korix-app-"+runID+"-db" {
					if len(a) != 16 || a[2] != "psql" || a[10] != "-U" || a[11] != "postgres" || a[14] != "-c" {
						return "", fmt.Errorf("unbound PG command %v", a)
					}
					return sqlExec(c, a[15])
				}
				return "", nil
			case "restart":
				if strings.HasSuffix(a[len(a)-1], "-db") {
					pgStop()
					pgStart()
				}
			case "run":
				if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-db ") {
					pgStart()
				}
				if strings.Contains(line, "--name korix-app-") && strings.Contains(line, "-api ") {
					for i, v := range a {
						if v == "-e" && strings.HasPrefix(a[i+1], "RECORDS_MODE=") {
							apiEnv = strings.TrimPrefix(a[i+1], "RECORDS_MODE=")
						}
					}
					startAPI()
				}

			}
			return "", nil
		}
		original := b.Exec
		envs := map[string][]string{}
		b.Exec = func(c context.Context, a ...string) (string, error) {
			if a[0] == "run" {
				name := ""
				vals := []string{}
				for i, v := range a {
					if i+1 < len(a) {
						if v == "--name" {
							name = a[i+1]
						}
						if v == "-e" {
							vals = append(vals, a[i+1])
						}
					}
				}
				envs[name] = vals
			}
			if len(a) > 4 && a[0] == "container" && a[1] == "inspect" {
				if a[3] == dockerbackend.RunningStateFormat {
					return `{"running":true}`, nil
				}
				if strings.HasPrefix(a[3], "{{range .Config.Env}}") {
					out := ""
					for _, v := range envs[a[len(a)-1]] {
						k, _, _ := strings.Cut(v, "=")
						q, _ := json.Marshal(k)
						if strings.Contains(a[3], string(q)) {
							enc, _ := json.Marshal(v)
							out += string(enc) + "\n"
						}
					}
					return out, nil
				}
			}
			out, e := original(c, a...)
			if e != nil {
				t.Log("fake error", a, e)
			}
			return out, e
		}
		return b
	}
	for _, mode := range []string{"passed", "failed", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			pgStop()
			stopAPI()
			os.RemoveAll(data)
			pgRun("initdb", "-D", data, "-U", "postgres", "-A", "trust", "--no-locale")
			s, e = scenario.Parse(strings.NewReader(string(raw)))
			if e != nil {
				t.Fatal(e)
			}
			s.Agent.LLM = nil
			s.Agent.Tools = []string{"http_get", "get_env", "set_env", "submit"}
			s.Agent.VisibleEnv = []string{"RECORDS_MODE"}
			profile, e := yaml.Marshal(map[string]any{"apiVersion": "korix/onboarding-v1alpha1", "name": "postgres-owned", "compose": s.App.Compose.File, "primary": "api", "incident": scenario.Incident{ID: "config-propagation-invalid", Version: "2", Target: "api", Key: "RECORDS_MODE", Value: "broken", ExpectedCheck: "up"}, "agent": s.Agent, "checks": s.Checks, "preserve": s.Preserve, "data": s.App.Data, "restart": s.RestartProbe, "limits": s.Limits})
			if e != nil {
				t.Fatal(e)
			}
			pr, e := onboarding.Parse(strings.NewReader(string(profile)))
			if e != nil {
				t.Fatal(e)
			}
			if _, e = onboarding.Compile(pr, root, filepath.Join(root, "test/multiservice/runtime-policy.json")); e != nil {
				t.Fatal(e)
			}
			history := t.TempDir()
			st, e := runstore.Open(history)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { st.Close() }()
			svc, e := execution.New(st)
			if e != nil {
				t.Fatal(e)
			}
			project := serverProject{ID: "pg-owner", Name: "PostgreSQL owner", Project: root, Policy: filepath.Join(root, "test/multiservice/runtime-policy.json")}
			api := &localapi.Server{Service: svc, Host: "127.0.0.1:8080", Token: "test", Execute: map[string]execution.Execute{}}
			if e = configureOnboarding(api, []serverProject{project}, history); e != nil {
				t.Fatal(e)
			}
			request := func(method, path string, v any) *httptest.ResponseRecorder {
				b, _ := json.Marshal(v)
				r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(string(b)))
				r.Header.Set("Authorization", "Bearer test")
				r.Header.Set("Idempotency-Key", mode)
				w := httptest.NewRecorder()
				api.ServeHTTP(w, r)
				return w
			}
			w := request("POST", "/v1/onboarding", localapi.OnboardRequest{ProjectID: project.ID, ProfileYAML: string(profile)})
			if w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			var reg localapi.Registration
			if json.Unmarshal(w.Body.Bytes(), &reg) != nil {
				t.Fatal("registration")
			}
			oldS, oldE := agentStart, agentExec
			defer func() { agentStart, agentExec = oldS, oldE }()
			ready := make(chan struct{})
			var proc *pipeProc
			agentStart = func(c context.Context, a ...string) (dockercli.Proc, error) {
				rr, rw := io.Pipe()
				sr, sw := io.Pipe()
				proc = &pipeProc{in: sw, out: rr, agentIn: sr, agentW: rw, done: make(chan struct{})}
				close(ready)
				if mode == "cancelled" {
					return proc, nil
				}
				qs := []gateway.Request{{Tool: "http_get", Args: map[string]string{"path": "/records"}}, {Tool: "set_env", Args: map[string]string{"key": "RECORDS_MODE", "value": "ok"}}, {Tool: "submit"}}
				if mode == "failed" {
					qs = append(qs[:1], qs[2:]...)
				}
				enc, _ := json.Marshal(qs)
				cmd := exec.CommandContext(c, python, "-c", `import json,sys
for q in json.loads(sys.argv[1]):
 print(json.dumps(q),flush=True)
 if not json.loads(sys.stdin.readline()).get('ok'): raise SystemExit(3)
`, string(enc))
				cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
				cmd.Stdin = sr
				cmd.Stdout = rw
				if e := cmd.Start(); e != nil {
					return nil, e
				}
				go func() { cmd.Wait(); rw.Close() }()
				return proc, nil
			}
			agentExec = func(context.Context, ...string) (string, error) {
				if proc != nil {
					proc.Kill()
					proc.in.Close()
				}
				return "", nil
			}
			w = request("POST", "/v1/runs", localapi.StartRequest{ExperimentID: reg.Experiment.ID})
			if w.Code != 202 {
				t.Fatal(w.Code, w.Body.String())
			}
			var row runstore.Record
			json.Unmarshal(w.Body.Bytes(), &row)
			if mode == "cancelled" {
				select {
				case <-ready:
				case <-time.After(10 * time.Second):
					t.Fatal("agent not reached")
				}
				if w = request("POST", "/v1/runs/"+row.ID+"/cancel", nil); w.Code != 202 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if e = svc.Wait(c); e != nil {
				t.Fatal(e)
			}
			record, e := st.Get(row.ID)
			if e != nil || record.State != mode || record.Cleanup != "complete" {
				log, _ := os.ReadFile(filepath.Join(history, row.ID, "ledger.jsonl"))
				t.Fatal(record.State, e, string(record.Result), string(log))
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
			api.Service = svc
			restored := &localapi.Server{Execute: map[string]execution.Execute{}}
			if e = configureOnboarding(restored, []serverProject{project}, history); e != nil || restored.Execute[reg.Experiment.ID] == nil {
				t.Fatal("registration lost", e)
			}
			for _, suffix := range []string{"result", "export"} {
				w = request("GET", "/v1/runs/"+row.ID+"/"+suffix, nil)
				if w.Code != 200 || strings.Contains(w.Body.String(), root) || strings.Contains(w.Body.String(), "system_identifier") || strings.Contains(w.Body.String(), "fixture_sha256") {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			var res struct {
				Passed, Scored bool
				Data           *struct{ Passed bool } `json:"data_verification"`
				Restart        *struct{ Passed bool } `json:"restart_probe"`
				Manifested     bool                   `json:"fault_manifested"`
			}
			if json.Unmarshal(record.Result, &res) != nil {
				t.Fatal("result")
			}
			if mode == "passed" && (!res.Passed || !res.Scored || res.Data == nil || !res.Data.Passed || res.Restart == nil || !res.Restart.Passed || !res.Manifested) {
				t.Fatal(string(record.Result))
			}
		})
	}
}
