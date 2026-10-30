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

	"github.com/Pskuntal1248/korix/internal/ackwork"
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
	"github.com/Pskuntal1248/korix/internal/sourcerepair"
	"go.yaml.in/yaml/v3"
	"io"
)

// Actual PostgreSQL server + Python HTTP app + Python/LangGraph agent and direct oracle.
// Container/network/image selection is simulated, NOT real Docker or model quality.
func TestNativePostgresAPIOnboardRunAndReopen(t *testing.T)       { nativePostgresAPI(t, false) }
func TestNativePostgresSourceAPIOnboardRunAndReopen(t *testing.T) { nativePostgresAPI(t, true) }
func TestNativePostgresAcknowledgedAPIOnboardRunAndReopen(t *testing.T) {
	nativePostgresAPIACK(t, true, true)
}
func nativePostgresAPI(t *testing.T, source bool) { nativePostgresAPIACK(t, source, false) }
func nativePostgresAPIACK(t *testing.T, source, ack bool) {
	nativePostgresAPIAll(t, source, ack, false)
}
func TestNativePostgresLockAPIOnboardRunAndReopen(t *testing.T) {
	nativePostgresAPIAll(t, false, false, true)
}
func TestNativePostgresFreshWorkAPIOnboardRunAndReopen(t *testing.T) {
	nativePostgresAPIProfile(t, true, true, false, true)
}
func nativePostgresAPIAll(t *testing.T, source, ack, lock bool) {
	nativePostgresAPIProfile(t, source, ack, lock, false)
}
func TestNativePostgresContinuityAPIOnboardRunAndReopen(t *testing.T) {
	nativePostgresAPIContinuity(t, true, true, false, true, true)
}
func TestNativePostgresLockContinuityAPIOnboardRunAndReopen(t *testing.T) {
	nativePostgresAPIContinuity(t, false, true, true, true, true)
}
func nativePostgresAPIProfile(t *testing.T, source, ack, lock, fresh bool) {
	nativePostgresAPIContinuity(t, source, ack, lock, fresh, false)
}
func nativePostgresAPIContinuity(t *testing.T, source, ack, lock, fresh, continuity bool) {
	python := os.Getenv("KORIX_NATIVE_PYTHON")
	if python == "" {
		t.Skip("explicit pinned Python required")
	}
	root, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	repo := root
	root = t.TempDir()
	for _, p := range []string{"test/multiservice/postgres-scenario.yaml", "test/multiservice/postgres-compose.yaml", "test/multiservice/postgres-seed.json", "test/multiservice/postgres-api/Dockerfile", "test/multiservice/postgres-api/app.py", "test/multiservice/runtime-policy.json", "test/agent-llm/agent/Dockerfile", "test/agent-llm/agent/agent.py"} {
		b, e := os.ReadFile(filepath.Join(repo, p))
		if e != nil {
			t.Fatal(e)
		}
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0700)
		os.WriteFile(filepath.Join(root, p), b, 0600)
	}
	good, _ := os.ReadFile(filepath.Join(root, "test/multiservice/postgres-api/app.py"))
	bad := strings.Replace(string(good), "os.environ.get('RECORDS_MODE','ok')", "'broken'", 1)
	os.WriteFile(filepath.Join(root, "broken.py"), []byte(bad), 0600)
	candidate := ""
	images := map[string]string{}
	apiImage := "sha256:" + strings.Repeat("b", 64)
	buildSeq := 0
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
		script := filepath.Join(root, "test/multiservice/postgres-api/app.py")
		if candidate != "" {
			script = candidate
		}
		apiProcess = exec.Command(python, script)
		apiProcess.Env = []string{"PATH=" + os.Getenv("PATH"), "TEST_BIND=127.0.0.1", "TEST_PORT=" + apiPort, "TEST_PSQL=" + filepath.Join(bin, "psql"), "DB_HOST=" + sock, "RECORDS_MODE=" + apiEnv, "PYTHONDONTWRITEBYTECODE=1", "ACK_WRITES=enabled"}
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
			case "build":
				buildSeq++
				image := fmt.Sprintf("sha256:%064x", buildSeq+100)
				for i, v := range a {
					if v == "-t" {
						images[a[i+1]] = image
					}
				}
				if strings.HasSuffix(a[len(a)-1], "source-candidate") {
					candidate = filepath.Join(a[len(a)-1], "app.py")
				}
			case "rm":
				if a[len(a)-1] == "korix-app-"+runID+"-api" {
					stopAPI()
				}

			case "container", "image":
				if a[1] != "inspect" {
					return "", nil
				}
				if a[3] == "{{json .Mounts}}" {
					return fmt.Sprintf(`[{"Type":"volume","Name":%q,"Destination":"/var/lib/postgresql/data","RW":true}]`, "korix-"+runID+"-records"), nil
				}
				if a[3] == dockercli.InvariantFormat {
					image := "sha256:" + strings.Repeat("b", 64)
					if a[len(a)-1] == "korix-app-"+runID+"-api" {
						image = apiImage
					}
					return `{"image":"` + image + `","memory":1,"nano_cpus":0,"pids":null,"readonly":true,"privileged":false,"network_mode":"n","cap_add":null,"cap_drop":null,"security_opt":null,"tmpfs":{}}`, nil
				}
				if a[0] == "image" && images[a[len(a)-1]] != "" {
					return images[a[len(a)-1]], nil
				}
				if a[0] == "container" && a[len(a)-1] == "korix-app-"+runID+"-api" {
					return apiImage, nil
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
				if a[1] == "-d" && lock {
					cmd := exec.Command(filepath.Join(bin, "psql"), "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", sock, "-U", "postgres", "-d", "postgres", "-c", a[len(a)-1])
					if e := cmd.Start(); e != nil {
						return "", e
					}
					go cmd.Wait()
					return "", nil
				}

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
					image := a[len(a)-1]
					if images[image] != "" {
						apiImage = images[image]
					}
					if strings.HasPrefix(image, "sha256:") {
						apiImage = image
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
			var cfg *sourcerepair.Config
			incident := scenario.Incident{ID: "config-propagation-invalid", Version: "2", Target: "api", Key: "RECORDS_MODE", Value: "broken", ExpectedCheck: "up"}
			candidate = ""
			apiImage = "sha256:" + strings.Repeat("b", 64)
			if source {
				cfg = &sourcerepair.Config{Service: "api", Inputs: []string{"Dockerfile", "app.py"}, Editable: []string{"app.py"}}
				incident = scenario.Incident{ID: "source-behavior-regression", Version: "2", Target: "api", Key: "app.py", Value: "broken.py", ExpectedCheck: "up"}
				s.Agent.Tools = []string{"http_get", "read_source", "write_source", "rebuild_app", "submit"}
			}

			if ack {
				cpath := filepath.Join(root, "test/multiservice/postgres-compose.yaml")
				text, _ := os.ReadFile(filepath.Join(repo, "test/multiservice/postgres-compose.yaml"))
				text = []byte(strings.Replace(string(text), "DB_HOST: db, RECORDS_MODE: ok", "DB_HOST: db, RECORDS_MODE: ok, ACK_WRITES: enabled", 1))
				os.WriteFile(cpath, text, 0600)
				rawAck, e := os.ReadFile(filepath.Join(repo, "test/multiservice/ack-work.json"))
				if e != nil {
					t.Fatal(e)
				}
				os.WriteFile(filepath.Join(root, "ack-pg.json"), []byte(strings.Replace(string(rawAck), "korix/sqlite-fixture-v1alpha1", "korix/postgres-fixture-v1alpha1", 1)), 0600)
				s.App.Data.Postgres.VerificationPolicy = "preserve-original"
				s.App.Data.Acknowledged = &ackwork.Config{Fixture: "ack-pg.json", Path: "/synthetic-write", Timing: "after-fault"}
				if fresh {
					s.App.Data.Acknowledged.Timing = "after-repair"
					s.App.Data.Acknowledged.ReadPath = "/records"
					if continuity {
						original := *s.App.Data.Acknowledged
						original.Timing = "after-fault"
						original.ReadPath = ""
						s.App.Data.Acknowledged = &original
						newWork := original
						newWork.Timing = "after-repair"
						newWork.ReadPath = "/records"
						newWork.Fixture = "fresh-pg.json"
						raw, _ := os.ReadFile(filepath.Join(root, "ack-pg.json"))
						raw = []byte(strings.ReplaceAll(strings.ReplaceAll(string(raw), "11,", "21,"), "12,", "22,"))
						os.WriteFile(filepath.Join(root, "fresh-pg.json"), raw, 0600)
						s.App.Data.Fresh = &newWork
					}
				}
				for i := range s.Checks {
					if s.Checks[i].ID == "declared-data" {
						s.Checks[i].JSONEquals = ""
						s.Checks[i].Body = "declared-second-record"
					}
				}
			}
			if lock {
				if continuity {
					s.App.Data.Acknowledged.Timing = ""
				}
				s.Stability = &scenario.Stability{Samples: 5, Interval: scenario.Duration{Duration: 2 * time.Second}}
				seed, _ := os.ReadFile(filepath.Join(repo, "test/multiservice/postgres-seed.json"))
				var f map[string]any
				json.Unmarshal(seed, &f)
				tables := f["tables"].([]any)
				var other map[string]any
				original, _ := json.Marshal(tables[0])
				json.Unmarshal(original, &other)
				other["name"] = "unaffected"
				f["tables"] = append(tables, other)
				seed, _ = json.Marshal(f)
				os.WriteFile(filepath.Join(root, "test/multiservice/postgres-seed.json"), seed, 0600)
				incident = scenario.Incident{ID: "dependency-postgres-lock", Version: "1", Target: "db", Key: "records", ExpectedCheck: "up"}
				s.Agent.Tools = []string{"postgres_lock_status", "release_postgres_lock", "submit"}
				s.Agent.AllowedServices = []string{"db"}
				s.Limits.Agent.Duration = 90 * time.Second
				s.Limits.Grade.Duration = 30 * time.Second
			}
			profile, e := yaml.Marshal(map[string]any{"apiVersion": "korix/onboarding-v1alpha1", "name": "postgres-owned", "compose": s.App.Compose.File, "primary": "api", "source": cfg, "incident": incident, "agent": s.Agent, "checks": s.Checks, "preserve": s.Preserve, "data": s.App.Data, "restart": s.RestartProbe, "limits": s.Limits, "stability": s.Stability})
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
				if source {
					content := string(good)
					if mode == "failed" {
						content = bad
					}
					qs = []gateway.Request{{Tool: "read_source", Args: map[string]string{"path": "app.py"}}, {Tool: "write_source", Args: map[string]string{"path": "app.py", "content": content}}, {Tool: "rebuild_app"}, {Tool: "submit"}}
				}
				if lock {
					qs = []gateway.Request{{Tool: "postgres_lock_status", Args: map[string]string{"service": "db"}}, {Tool: "release_postgres_lock", Args: map[string]string{"service": "db"}}, {Tool: "submit"}}
					if mode == "failed" {
						qs = append(qs[:1], qs[2:]...)
					}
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
			if ack && (!fresh || mode == "passed") {
				receipt, e := os.ReadFile(filepath.Join(history, row.ID, "acknowledged-work.jsonl"))
				if e != nil || strings.Count(string(receipt), `"state":"acknowledged"`) != 2 {
					t.Fatal("ACK private history missing", string(receipt), e)
				}
				if fresh {
					var events []ackwork.Event
					for _, line := range strings.Split(strings.TrimSpace(string(receipt)), "\n") {
						var ev ackwork.Event
						if e = json.Unmarshal([]byte(line), &ev); e != nil {
							t.Fatal(e)
						}
						events = append(events, ev)
					}
					state, e := ackwork.InspectRecovery(2, strings.Repeat("a", 64), events)
					if e != nil || !state.JournalVerified || state.Acknowledged != 2 {
						t.Fatal("ACK journal contaminated", state, e)
					}
					proof, e := os.ReadFile(filepath.Join(history, row.ID, "fresh-work.jsonl"))
					if e != nil || !strings.Contains(string(proof), `"state":"fresh_read_verified"`) {
						t.Fatal("fresh confirmation absent", string(proof), e)
					}
				}
				var r struct {
					Ack *ackwork.Report `json:"acknowledged_work"`
				}
				if fresh {
					var rr struct {
						Fresh *ackwork.Report `json:"fresh_work"`
					}
					json.Unmarshal(record.Result, &rr)
					r.Ack = rr.Fresh
				}
				if json.Unmarshal(record.Result, &r) != nil || r.Ack == nil || !r.Ack.Passed || r.Ack.Acknowledged != 2 {
					t.Fatal("ACK summary missing", string(record.Result))
				}
			}
			if lock {
				receipt, e := os.ReadFile(filepath.Join(history, row.ID, "postgres-lock.jsonl"))
				if e != nil || !strings.Contains(string(receipt), `"state":"lock_confirmed"`) || mode == "passed" && !strings.Contains(string(receipt), `"state":"release_confirmed"`) {
					t.Fatal("private lock evidence absent", string(receipt), e)
				}
			}
			if continuity {
				timeline := request("GET", "/v1/runs/"+row.ID+"/actions", nil)
				var calls localapi.ActionTimeline
				if timeline.Code != 200 || json.Unmarshal(timeline.Body.Bytes(), &calls) != nil || !calls.Available || !calls.Correlated || mode != "cancelled" && (calls.Completed == 0 || calls.Uncertain != 0) {
					t.Fatal("action history unavailable", timeline.Code, timeline.Body.String())
				}
				code, view, se := do("inspect-run", "--out", filepath.Join(history, row.ID))
				if code != 0 || !strings.Contains(view, `"fresh_recovery"`) || !strings.Contains(view, `"acknowledged_recovery"`) {
					t.Fatal("separate recovery histories lost", code, view, se)
				}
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
			for _, suffix := range []string{"result", "export", "actions"} {
				w = request("GET", "/v1/runs/"+row.ID+"/"+suffix, nil)
				if continuity && mode == "passed" {
					freshReceipts, e := os.ReadFile(filepath.Join(history, row.ID, "fresh-write-receipts.jsonl"))
					if e != nil || strings.Count(string(freshReceipts), `"state":"acknowledged"`) != 2 {
						t.Fatal("fresh receipts lost", string(freshReceipts), e)
					}
				}
				if suffix != "actions" && fresh && mode == "passed" && !strings.Contains(w.Body.String(), `"fresh_work"`) {
					t.Fatal("fresh summary lost on reopen", w.Body.String())
				}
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
			if source && mode != "cancelled" && !strings.Contains(string(record.Result), `"source_repair"`) {
				t.Fatal("source evidence absent", string(record.Result))
			}
			if mode == "passed" && (!res.Passed || !res.Scored || res.Data == nil || !res.Data.Passed || res.Restart == nil || !res.Restart.Passed || !res.Manifested) {
				t.Fatal(string(record.Result))
			}
		})
	}
}
