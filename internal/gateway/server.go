package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Executor is what the gateway needs from the app side. The gateway never
// sees Docker; the backend implements this. Env returns the app's CURRENT
// environment (what the running app has now, including any injected fault);
// the gateway decides what the agent may see of it.
type Executor interface {
	Env(ctx context.Context) (map[string]string, error)
	// SetEnv changes one variable on the CURRENT configuration and returns a
	// short factual note about side effects (for example that the app was
	// recreated). It must not return the value.
	SetEnv(ctx context.Context, key, value string) (note string, err error)
}

// Broker answers llm calls. It lives on the Korix side: destination, model
// and credentials are fixed by the operator, and the agent only supplies a
// prompt. An implementation must pin its endpoint, refuse redirects, bound
// the reply size and honour ctx. Provider-neutral on purpose.
type NativeBroker interface {
	CompleteNative(ctx context.Context, history string) (string, error)
}

type Broker interface {
	Complete(ctx context.Context, prompt string) (string, error)
}

// Response is the only shape an agent ever receives.
type Response struct {
	OK     bool   `json:"ok"`
	Output string `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Server serves tool calls for ONE run. It is an http.Handler and does not
// listen: how an agent container reaches it is a separate, unverified
// decision (see docs/agent-runtime.md). Whatever the transport, every call
// needs the per-run bearer token.
type Server struct {
	Telemetry TelemetryRoutes
	Policy    *Policy
	Token     string
	Exec      Executor
	// Broker serves the llm tool; nil means llm is allowed but not available.
	Broker Broker
	// VisibleEnv: names whose values get_env may show. All others are hidden.
	VisibleEnv        map[string]bool
	AllowedServices   map[string]bool
	ServiceEnvKeys    map[string]map[string]bool
	ServiceConfigKeys map[string]map[string]bool
	// Audit receives one ledger-safe line per call. Never a token or a value.
	Trace  func(TraceEvent) error // private local trajectory, never browser projection
	Record func(Action) error     // value-free structured durable evidence; errors fail closed
	Audit  func(line string)

	// Ledger, when set, is the experiment's aggregate budget: every non-llm
	// tool call consumes one engine step. llm calls reserve through the
	// broker instead, so a call is never double-counted.
	Ledger interface{ Step() error }

	// RequireDiagnosisBeforeMutation splits the run into a read-only
	// diagnosis phase and a repair phase: mutating tools stay locked until
	// submit_diagnosis records the agent's diagnosis. Set when the scenario
	// declares a diagnosis expectation; off keeps single-phase behavior.
	RequireDiagnosisBeforeMutation bool
	Phases                         PhaseLimits
	phaseStarted                   bool
	phaseStartedAt                 time.Time
	phaseClock                     func() time.Time // test-only clock; not agent input
	phaseStopped                   bool
	phaseCalls                     [2]int
	phaseLLMCalls                  [2]int

	mu                 sync.Mutex // one call at a time: a set_env recreate must not interleave
	submitted          bool
	diagnosisSubmitted bool
	closed             bool
	calls              int
	actionSeq          uint64
	actionMu           sync.Mutex
	llmCalls           int
	once               sync.Once
	done               chan struct{}
}

// SubmitCh is closed when the agent calls submit.
func (s *Server) SubmitCh() <-chan struct{} {
	s.once.Do(func() { s.done = make(chan struct{}) })
	return s.done
}

// Close ends the run's access: later calls get 410. Call it at the end of the
// agent phase, before grading.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

// Submitted reports whether the agent ended the run with submit.
func (s *Server) Submitted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.submitted
}

func (s *Server) audit(format string, a ...any) {
	if s.Audit != nil {
		s.Audit(fmt.Sprintf(format, a...))
	}
}

func reply(w http.ResponseWriter, code int, r Response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(r)
}

// Handler returns the single endpoint: POST /v1/call.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/call", s.call)
	return mux
}

func (s *Server) call(w http.ResponseWriter, req *http.Request) {
	// Authenticate before reading the body or saying anything useful.
	got := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
	if !TokenMatches(s.Token, got) {
		s.audit("auth failed")
		reply(w, http.StatusUnauthorized, Response{Error: "unauthorized"})
		return
	}
	if req.Method != http.MethodPost {
		reply(w, http.StatusMethodNotAllowed, Response{Error: "POST only"})
		return
	}
	l := s.Policy.Limits
	maxBody := l.MaxCommand + l.MaxWrite + 4096
	if l.MaxPrompt > 0 && l.MaxPrompt <= 128<<10 && 6*l.MaxPrompt+4096 > maxBody {
		maxBody = 6*l.MaxPrompt + 4096
	}
	req.Body = http.MaxBytesReader(w, req.Body, int64(maxBody))
	// Charge malformed authenticated requests too, before parsing or effects.
	if !s.take() {
		reply(w, http.StatusTooManyRequests, Response{Error: "call budget for this run is used up"})
		return
	}
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		reply(w, http.StatusBadRequest, Response{Error: "bad request body"})
		return
	}
	r, err := decodeRequest(raw)
	if err != nil {
		reply(w, http.StatusBadRequest, Response{Error: "bad request body"})
		return
	}
	code, resp := s.do(req.Context(), r)
	reply(w, code, resp)
}

// take counts one call against the run's budget. Every request counts, even a
// refused or malformed one, so garbage cannot be sent forever and a loop of
// set_env cannot recreate the app without bound.
func (s *Server) take() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.calls <= s.Policy.Limits.MaxCalls
}

// TraceEvent carries permitted requests/responses to the controller retention filter.
// It is private local
// evidence. It can contain app/model data and must not be treated as scrubbed.
type TraceEvent struct {
	Sequence uint64    `json:"sequence"`
	Tool     string    `json:"tool"`
	Stage    string    `json:"stage"`
	At       string    `json:"occurred_at"`
	Request  *Request  `json:"request,omitempty"`
	Status   int       `json:"status,omitempty"`
	Response *Response `json:"response,omitempty"`
}

type Action struct {
	Sequence    uint64 `json:"sequence,omitempty"`
	Tool        string `json:"tool"`
	Stage       string `json:"stage"`
	Status      int    `json:"status,omitempty"`
	OutputBytes int    `json:"output_bytes,omitempty"`
	At          string `json:"occurred_at"`
}

func (s *Server) record(sequence uint64, tool, stage string, status, n int) error {
	if s.Record == nil {
		return nil
	}
	if !known[tool] {
		tool = "unknown"
	}
	return s.Record(Action{Sequence: sequence, Tool: tool, Stage: stage, Status: status, OutputBytes: n, At: time.Now().UTC().Format(time.RFC3339Nano)})
}

// Do runs one already-authenticated call and returns an HTTP-style status
// with the response. The HTTP handler and the stream transport both use it, so
// policy, serialisation, deadlines and audit are the same on either path.
func (s *Server) Do(ctx context.Context, r Request) (int, Response) {
	if !s.take() {
		s.audit("refused: call budget of %d used", s.Policy.Limits.MaxCalls)
		return http.StatusTooManyRequests, Response{Error: "call budget for this run is used up"}
	}
	return s.do(ctx, r)
}

func (s *Server) do(ctx context.Context, r Request) (status int, response Response) {
	s.actionMu.Lock()
	s.actionSeq++
	sequence := s.actionSeq
	startErr := s.record(sequence, r.Tool, "started", 0, 0)
	s.actionMu.Unlock()
	if startErr != nil {
		return http.StatusInternalServerError, Response{Error: "run evidence unavailable"}
	}
	defer func() {
		if e := s.record(sequence, r.Tool, "ended", status, len(response.Output)); e != nil {
			status = http.StatusInternalServerError
			response = Response{Error: "run evidence unavailable"}
		}
	}()
	if err := s.Policy.Check(r); err != nil {
		s.audit("refused: %s", Audit(r))
		return http.StatusForbidden, Response{Error: err.Error()}
	}
	if (r.Tool == ToolSetServiceConfig || r.Tool == "get_service_config") && (!s.AllowedServices[r.Args["service"]] || !s.ServiceConfigKeys[r.Args["service"]][r.Args["key"]]) {
		return http.StatusForbidden, Response{Error: "config outside declared write scope"}
	}
	if (r.Tool == ToolSetServiceEnv || r.Tool == "get_service_env") && (!s.AllowedServices[r.Args["service"]] || !s.ServiceEnvKeys[r.Args["service"]][r.Args["key"]]) {
		return http.StatusForbidden, Response{Error: "service config outside write scope"}
	}
	if (r.Tool == ToolPostgresLockStatus || r.Tool == ToolReleasePostgresLock || r.Tool == ToolReplayAcknowledged || r.Tool == ToolRestoreSQLite || r.Tool == ToolRestoreServiceCPU || r.Tool == ToolReconnectService || r.Tool == ToolServiceHTTPGet || r.Tool == ToolServiceMetrics || r.Tool == ToolServiceLogs || r.Tool == ToolServiceStatus || r.Tool == ToolRestartService) && !s.AllowedServices[r.Args["service"]] {
		return http.StatusForbidden, Response{Error: "service outside this agent scope"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.submitted {
		return http.StatusGone, Response{Error: "this run no longer accepts calls"}
	}
	phaseCtx, phaseCancel, phaseErr := s.phaseContext(ctx, r.Tool)
	defer phaseCancel()
	if phaseErr != nil {
		return http.StatusTooManyRequests, Response{Error: "agent phase bound reached or invalid; stop attempt"}
	}
	callTimeout := s.Policy.Limits.CallTimeout
	if r.Tool == ToolLLM && s.Policy.Limits.ModelTimeout > 0 {
		callTimeout = s.Policy.Limits.ModelTimeout
	}
	if r.Tool == "wait_tool" {
		n, _ := strconv.Atoi(r.Args["seconds"])
		if time.Duration(n+1)*time.Second > callTimeout {
			callTimeout = time.Duration(n+1) * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(phaseCtx, callTimeout)
	defer cancel()
	s.audit("call: %s", Audit(r))
	if s.Trace != nil {
		seq := sequence
		if e := s.Trace(TraceEvent{Sequence: seq, Tool: r.Tool, Stage: "started", At: time.Now().UTC().Format(time.RFC3339Nano), Request: &r}); e != nil {
			return http.StatusInternalServerError, Response{Error: "private trajectory unavailable"}
		}
		defer func() {
			if e := s.Trace(TraceEvent{Sequence: seq, Tool: r.Tool, Stage: "ended", At: time.Now().UTC().Format(time.RFC3339Nano), Status: status, Response: &response}); e != nil {
				status = http.StatusInternalServerError
				response = Response{Error: "private trajectory unavailable"}
			}
		}()
	}

	if mutatingTool(r.Tool) {
		if guard, ok := s.Exec.(interface{ ActionConstraintError() error }); ok && guard.ActionConstraintError() != nil {
			return http.StatusBadGateway, Response{Error: "controller action constraints are already failed"}
		}
	}
	if s.Ledger != nil && r.Tool != ToolLLM {
		if e := s.Ledger.Step(); e != nil {
			s.audit("refused: %s beyond the experiment step/time bound", r.Tool)
			return http.StatusTooManyRequests, Response{Error: "experiment step/time bound reached; stopping"}
		}
	}
	if (mutatingTool(r.Tool) || r.Tool == ToolSubmit) && s.RequireDiagnosisBeforeMutation && !s.diagnosisSubmitted {
		s.audit("refused: %s before the diagnosis phase was submitted", r.Tool)
		return http.StatusConflict, Response{Error: "repair mutation/submission is locked until the diagnosis is submitted with submit_diagnosis"}
	}
	if ctx.Err() != nil {
		return http.StatusTooManyRequests, Response{Error: "controller call deadline reached before effect"}
	}
	out, err := s.dispatch(ctx, r)
	// A timed-out in-flight phase cannot gain another allowance through a late
	// diagnosis response. Effects may have occurred; stop instead of retrying.
	if ctx.Err() != nil && s.Phases.enabled() {
		s.phaseStopped = true
		return http.StatusTooManyRequests, Response{Error: "agent phase/call deadline reached; stop attempt"}
	}
	// Controller-only post-effect checkpoint. Even failed mutations may have effects.
	if mutatingTool(r.Tool) {
		if guard, ok := s.Exec.(interface{ CheckActionConstraints(context.Context) error }); ok {
			if e := guard.CheckActionConstraints(ctx); e != nil {
				return http.StatusBadGateway, Response{Error: "controller action constraints could not be confirmed"}
			}
		}
	}

	switch {
	case errors.Is(err, errLLMBudget):
		s.audit("refused: llm budget of %d used", s.Policy.Limits.MaxLLMCalls)
		return http.StatusTooManyRequests, Response{Error: "llm call budget for this run is used up"}
	case errors.Is(err, errNotBuilt):
		return http.StatusNotImplemented, Response{Error: err.Error()}
	case err != nil:
		// The cause can carry docker output, host paths or config details, so
		// the agent gets only that it failed; the audit keeps a bounded copy.
		e := Scrub(err.Error())
		if len(e) > 300 {
			e = e[:300] + "..."
		}
		s.audit("failed: %s: %s", r.Tool, e)
		return http.StatusBadGateway, Response{Error: "the tool failed; the cause is recorded for the run's operator only"}
	}
	if r.Tool == ToolLLM && r.Args["anthropic"] != "" {
		if len(out) > 128<<10 {
			return http.StatusBadGateway, Response{Error: "native output bound"}
		}
		return http.StatusOK, Response{OK: true, Output: out}
	}
	return http.StatusOK, Response{OK: true, Output: s.Policy.Truncate(out)}
}

// ServeStream serves calls over a private pipe: one JSON Request per line in,
// one JSON Response per line out. There is no token because the pipe belongs
// to this run's agent process alone; nothing else can write to it. It returns
// when the input ends, the context ends, access is closed, or after the
// response to submit. A line longer than the policy's size bounds ends the
// stream with an error line.
func (s *Server) ServeStream(ctx context.Context, in io.Reader, out io.Writer) error {
	l := s.Policy.Limits
	maxLine := l.MaxCommand + l.MaxWrite + 4096
	if l.MaxPrompt > 0 && l.MaxPrompt <= 128<<10 && 6*l.MaxPrompt+4096 > maxLine {
		maxLine = 6*l.MaxPrompt + 4096
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		var r Request
		var resp Response
		switch {
		case !s.take():
			resp = Response{Error: "call budget for this run is used up"}
		default:
			var err error
			r, err = decodeRequest(sc.Bytes())
			if err != nil {
				resp = Response{Error: "bad request line"}
			} else {
				_, resp = s.do(ctx, r)
			}
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
		if r.Tool == ToolSubmit && resp.OK {
			return nil
		}
		s.mu.Lock()
		stop := s.closed
		s.mu.Unlock()
		if stop || ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := sc.Err(); err != nil {
		_ = enc.Encode(Response{Error: "request line too long or unreadable; closing"})
		return err
	}
	return nil
}

var errLLMBudget = errors.New("llm call budget used up")

var errNotBuilt = errors.New("this tool is allowed by the scenario but not implemented in this build")

func (s *Server) dispatch(ctx context.Context, r Request) (string, error) {
	if telemetryTool(r.Tool) {
		return s.telemetry(ctx, r)
	}
	switch r.Tool {
	case "wait_tool":
		n, _ := strconv.Atoi(r.Args["seconds"])
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(n) * time.Second):
			return "bounded wait completed", nil
		}
	case "get_service_env", "get_service_config":
		v, ok := s.Exec.(interface {
			GetServiceEnv(context.Context, string, string) (string, error)
			GetServiceConfig(context.Context, string, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		var value string
		var e error
		if r.Tool == "get_service_env" {
			value, e = v.GetServiceEnv(ctx, r.Args["service"], r.Args["key"])
		} else {
			value, e = v.GetServiceConfig(ctx, r.Args["service"], r.Args["key"])
		}
		if e != nil {
			return "", e
		}
		raw, e := json.Marshal(map[string]string{"value": value})
		return string(raw), e
	case ToolBenchmarkStatus:
		stage := "mitigation"
		if s.RequireDiagnosisBeforeMutation && !s.diagnosisSubmitted {
			stage = "diagnosis"
		}
		if s.submitted || s.closed {
			stage = "done"
		}
		return `{"stage":"` + stage + `"}`, nil
	case ToolPostgresLockStatus, ToolReleasePostgresLock:
		adapter, ok := s.Exec.(interface {
			PostgresLockStatus(context.Context, string) (string, error)
			ReleasePostgresLock(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		if r.Tool == ToolPostgresLockStatus {
			return adapter.PostgresLockStatus(ctx, r.Args["service"])
		}
		return adapter.ReleasePostgresLock(ctx, r.Args["service"])
	case ToolReplayAcknowledged:
		replayer, ok := s.Exec.(interface {
			ReplayAcknowledgedWork(context.Context, string) (string, error)
		})
		if !ok {
			return "", errors.New("replay adapter unavailable")
		}
		return replayer.ReplayAcknowledgedWork(ctx, r.Args["service"])
	case ToolRestoreSQLite:
		restorer, ok := s.Exec.(interface {
			RestoreSQLiteBackup(context.Context, string) (string, error)
		})
		if !ok {
			return "", errors.New("restore adapter unavailable")
		}
		return restorer.RestoreSQLiteBackup(ctx, r.Args["service"])
	case ToolSetServiceConfig:
		editor, ok := s.Exec.(interface {
			SetServiceConfig(context.Context, string, string, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return editor.SetServiceConfig(ctx, r.Args["service"], r.Args["key"], r.Args["value"])
	case ToolSetServiceEnv:
		editor, ok := s.Exec.(interface {
			SetServiceEnv(context.Context, string, string, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return editor.SetServiceEnv(ctx, r.Args["service"], r.Args["key"], r.Args["value"])
	case ToolServiceHTTPGet:
		observer, ok := s.Exec.(interface {
			ServiceHTTPGet(context.Context, string, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return observer.ServiceHTTPGet(ctx, r.Args["service"], r.Args["path"])
	case ToolReadSource:
		v, ok := s.Exec.(interface {
			ReadSource(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return v.ReadSource(ctx, r.Args["path"])
	case ToolWriteSource:
		v, ok := s.Exec.(interface {
			WriteSource(context.Context, string, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return v.WriteSource(ctx, r.Args["path"], r.Args["content"])
	case ToolRebuildApp:
		v, ok := s.Exec.(interface {
			RebuildApp(context.Context) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return v.RebuildApp(ctx)
	case ToolServiceMetrics:
		observer, ok := s.Exec.(interface {
			ServiceMetrics(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return observer.ServiceMetrics(ctx, r.Args["service"])
	case ToolAppMetrics:
		observer, ok := s.Exec.(interface {
			AppMetrics(context.Context) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return observer.AppMetrics(ctx)
	case ToolAppStatus:
		observer, ok := s.Exec.(interface {
			ServiceStatus(context.Context) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return observer.ServiceStatus(ctx)
	case ToolLogs:
		observer, ok := s.Exec.(interface {
			ServiceLogs(context.Context) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return observer.ServiceLogs(ctx)
	case ToolServiceLogs:
		logs, ok := s.Exec.(interface {
			ServiceLogs(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return logs.ServiceLogs(ctx, r.Args["service"])
	case ToolRestoreServiceCPU:
		restorer, ok := s.Exec.(interface {
			RestoreServiceCPU(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return restorer.RestoreServiceCPU(ctx, r.Args["service"])
	case ToolReconnectService:
		restorer, ok := s.Exec.(interface {
			ReconnectService(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return restorer.ReconnectService(ctx, r.Args["service"])
	case ToolServiceStatus, ToolRestartService:
		services, ok := s.Exec.(interface {
			ServiceStatus(context.Context, string) (string, error)
			RestartService(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		if r.Tool == ToolServiceStatus {
			return services.ServiceStatus(ctx, r.Args["service"])
		}
		return services.RestartService(ctx, r.Args["service"])
	case ToolRestartApp:
		restarter, ok := s.Exec.(interface {
			RestartApp(context.Context) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return restarter.RestartApp(ctx)
	case ToolHTTPGet:
		observer, ok := s.Exec.(interface {
			HTTPGet(context.Context, string) (string, error)
		})
		if !ok {
			return "", errNotBuilt
		}
		return observer.HTTPGet(ctx, r.Args["path"])
	case ToolGetEnv:
		env, err := s.Exec.Env(ctx)
		if err != nil {
			return "", err
		}
		return s.renderEnv(env), nil
	case ToolSetEnv:
		note, err := s.Exec.SetEnv(ctx, r.Args["key"], r.Args["value"])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("set %s (value not echoed). %s", r.Args["key"], note), nil
	case ToolLLM:
		if s.Broker == nil {
			return "", errNotBuilt
		}
		s.llmCalls++
		if s.llmCalls > s.Policy.Limits.MaxLLMCalls {
			return "", errLLMBudget
		}
		if body, ok := r.Args["anthropic"]; ok {
			broker, ok := s.Broker.(interface {
				CompleteAnthropic(context.Context, string) (string, error)
			})
			if !ok {
				return "", errNotBuilt
			}
			return broker.CompleteAnthropic(ctx, body)
		}
		if mode, ok := r.Args["preflight"]; ok {
			broker, ok := s.Broker.(interface {
				CompletePreflight(context.Context, string) (string, error)
			})
			if !ok {
				return "", errNotBuilt
			}
			return broker.CompletePreflight(ctx, mode)
		}
		if history, ok := r.Args["messages"]; ok {
			b, ok := s.Broker.(NativeBroker)
			if !ok {
				return "", errNotBuilt
			}
			return b.CompleteNative(ctx, history)
		}
		return s.Broker.Complete(ctx, r.Args["prompt"])
	case ToolSubmitDiagnosis:
		v, ok := s.Exec.(interface {
			SubmitDiagnosis(context.Context, string, string) error
		})
		if !ok {
			return "", errNotBuilt
		}
		if e := v.SubmitDiagnosis(ctx, r.Args["component"], r.Args["cause"]); e != nil {
			return "", e
		}
		s.diagnosisSubmitted = true
		s.phaseStartedAt = s.phaseNow()
		return "diagnosis recorded; correctness withheld; repair submission remains separate", nil
	case ToolSubmit:
		s.submitted = true
		s.SubmitCh() // ensure created
		close(s.done)
		return "submitted; no further calls are accepted", nil
	}
	return "", errNotBuilt
}

// renderEnv shows only the variables the scenario author opted in
// (VisibleEnv), name and value. Every other variable is counted but neither
// named nor valued, because a name can itself be information (a fault key, a
// service name). Korix's own variables are not counted. The "@" rule below is
// a cheap guard against a URL with credentials, NOT credential protection: a
// secret in any other shape under an opted-in name is shown, so only opt in
// names whose values are safe for the agent to read.
func (s *Server) renderEnv(env map[string]string) string {
	var shown []string
	hidden := 0
	for k := range env {
		switch {
		case strings.HasPrefix(strings.ToUpper(k), "KORIX_"):
		case s.VisibleEnv[k]:
			shown = append(shown, k)
		default:
			hidden++
		}
	}
	sort.Strings(shown)
	var b strings.Builder
	for _, k := range shown {
		v := env[k]
		if strings.Contains(v, "@") {
			v = "<hidden: looks like it contains credentials>"
		}
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	fmt.Fprintf(&b, "(%d other variables set; names and values hidden)\n", hidden)
	return b.String()
}

func mutatingTool(tool string) bool {
	switch tool {
	case ToolShell, ToolWriteFile, ToolReleasePostgresLock, ToolWriteSource, ToolRebuildApp, ToolSetEnv, ToolSetServiceEnv, ToolSetServiceConfig, ToolRestartApp, ToolRestartService, ToolReconnectService, ToolRestoreServiceCPU, ToolRestoreSQLite, ToolReplayAcknowledged:
		return true
	}
	return false
}
