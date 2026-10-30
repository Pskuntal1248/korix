// Package gateway holds the pure rules for the tool gateway that will stand
// between an agent and its app (see docs/agent-runtime.md). It is types,
// policy checks, redaction and per-run auth only. Nothing here executes a
// command, talks to Docker or is exposed to an agent yet.
package gateway

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/diagnosis"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Tool names the gateway can serve. A scenario's agent.tools allowlist selects
// among them; anything else is refused.
const (
	ToolPostgresLockStatus  = "postgres_lock_status"
	ToolReleasePostgresLock = "release_postgres_lock"
	ToolReadSource          = "read_source"
	ToolWriteSource         = "write_source"
	ToolRebuildApp          = "rebuild_app"
	ToolReplayAcknowledged  = "replay_acknowledged_work"
	ToolSubmitDiagnosis     = "submit_diagnosis"
	ToolRestoreSQLite       = "restore_sqlite_backup"
	ToolSetServiceConfig    = "set_service_config"
	ToolRestoreServiceCPU   = "restore_service_cpu"
	ToolReconnectService    = "reconnect_service"
	ToolServiceMetrics      = "service_metrics"
	ToolServiceLogs         = "service_logs"
	ToolServiceHTTPGet      = "service_http_get"
	ToolSetServiceEnv       = "set_service_env"
	ToolServiceStatus       = "service_status"
	ToolRestartService      = "restart_service"
	ToolShell               = "shell"
	ToolReadFile            = "read_file"
	ToolWriteFile           = "write_file"
	ToolLogs                = "logs"
	ToolAppStatus           = "app_status"
	ToolBenchmarkStatus     = "benchmark_status"
	ToolAppMetrics          = "app_metrics"
	ToolHTTPGet             = "http_get"
	ToolGetEnv              = "get_env"
	ToolSetEnv              = "set_env"
	ToolRestartApp          = "restart_app"
	ToolSubmit              = "submit"
	// ToolLLM asks the operator-configured model broker for one completion.
	// The agent sends only a prompt: it cannot choose the model, endpoint or
	// key, and it never holds the key (the broker runs in the Korix process).
	ToolLLM = "llm"
)

var known = map[string]bool{"get_alerts": true, "wait_tool": true, "get_service_env": true, "get_service_config": true, "get_metrics": true, "get_traces": true, "get_services": true, "get_operations": true, "get_dependency_graph": true, ToolBenchmarkStatus: true, ToolAppMetrics: true, ToolAppStatus: true, ToolPostgresLockStatus: true, ToolReleasePostgresLock: true, ToolReadSource: true, ToolWriteSource: true, ToolRebuildApp: true, ToolSubmitDiagnosis: true,
	ToolReplayAcknowledged: true, ToolRestoreSQLite: true, ToolSetServiceConfig: true, ToolRestoreServiceCPU: true, ToolReconnectService: true, ToolServiceHTTPGet: true, ToolSetServiceEnv: true, ToolServiceMetrics: true, ToolServiceLogs: true, ToolServiceStatus: true, ToolRestartService: true, ToolShell: true, ToolReadFile: true, ToolWriteFile: true, ToolLogs: true,
	ToolHTTPGet: true, ToolGetEnv: true, ToolSetEnv: true, ToolRestartApp: true, ToolSubmit: true, ToolLLM: true,
}

// Request is one tool call from the agent.
type Request struct {
	Tool string            `json:"tool"`
	Args map[string]string `json:"args,omitempty"`
}

// Limits bound what one call may cost. Zero values take the defaults.
type Limits struct {
	MaxCommand   int           // bytes of a shell command
	MaxWrite     int           // bytes written by write_file
	MaxOutput    int           // bytes returned to the agent
	CallTimeout  time.Duration // deadline for one non-model call
	ModelTimeout time.Duration // explicit family model-call hard bound; zero uses CallTimeout
	MaxCalls     int           // calls (including refused and malformed ones) per run
	MaxPrompt    int           // bytes of one llm prompt
	MaxLLMCalls  int           // llm completions per run (each may cost money or quota)
}

const (
	DefaultMaxCommand  = 4 << 10
	DefaultMaxWrite    = 256 << 10
	DefaultMaxOutput   = 64 << 10
	DefaultCallTimeout = 30 * time.Second
	DefaultMaxCalls    = 100
	DefaultMaxPrompt   = 32 << 10
	DefaultMaxLLMCalls = 20
)

func (l Limits) withDefaults() Limits {
	if l.MaxCommand <= 0 {
		l.MaxCommand = DefaultMaxCommand
	}
	if l.MaxWrite <= 0 {
		l.MaxWrite = DefaultMaxWrite
	}
	if l.MaxOutput <= 0 {
		l.MaxOutput = DefaultMaxOutput
	}
	if l.MaxCalls <= 0 {
		l.MaxCalls = DefaultMaxCalls
	}
	if l.MaxPrompt <= 0 {
		l.MaxPrompt = DefaultMaxPrompt
	}
	if l.MaxLLMCalls <= 0 {
		l.MaxLLMCalls = DefaultMaxLLMCalls
	}
	if l.CallTimeout <= 0 {
		l.CallTimeout = DefaultCallTimeout
	}
	return l
}

// Policy decides whether a call may proceed. It does not execute anything.
type Policy struct {
	Allowed map[string]bool // tool allowlist from the scenario
	// WritableRoots are absolute directories write_file may target. Empty
	// means write_file is refused (the app filesystem is read-only).
	WritableRoots []string
	Limits        Limits
}

// NewPolicy builds a policy from a scenario's tool allowlist. Unknown tool
// names are an error, so a typo cannot silently widen or narrow access.
func NewPolicy(tools []string, writableRoots []string, l Limits) (*Policy, error) {
	p := &Policy{Allowed: map[string]bool{}, WritableRoots: writableRoots, Limits: l.withDefaults()}
	for _, t := range tools {
		if !known[t] {
			return nil, fmt.Errorf("unknown tool %q (known: %s)", t, strings.Join(knownNames(), ", "))
		}
		p.Allowed[t] = true
	}
	for _, r := range writableRoots {
		if !path.IsAbs(r) || path.Clean(r) != r || r == "/" {
			return nil, fmt.Errorf("writable root %q must be a clean absolute path other than /", r)
		}
	}
	return p, nil
}

func knownNames() []string {
	var n []string
	for k := range known {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// ErrDenied marks a refused call.
var ErrDenied = errors.New("gateway: call refused")

func deny(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrDenied, fmt.Sprintf(format, a...))
}

// Check validates a request. It is necessary, not sufficient: a path that
// passes the lexical rules here must still be resolved inside the container
// (symlinks) and re-checked against the same roots before any write.
func (p *Policy) Check(r Request) error {
	if !known[r.Tool] {
		return deny("unknown tool %q", r.Tool)
	}
	if !p.Allowed[r.Tool] {
		return deny("tool %q is not in this scenario's allowlist", r.Tool)
	}
	l := p.Limits
	if telemetryTool(r.Tool) {
		return checkTelemetry(r)
	}
	switch r.Tool {
	case ToolShell:
		c := r.Args["command"]
		if strings.TrimSpace(c) == "" {
			return deny("shell needs a command")
		}
		if len(c) > l.MaxCommand {
			return deny("command is %d bytes, limit %d", len(c), l.MaxCommand)
		}
	case ToolReadFile:
		if err := cleanAbs(r.Args["path"]); err != nil {
			return err
		}
	case ToolWriteFile:
		if len(p.WritableRoots) == 0 {
			return deny("write_file is refused: this app filesystem is read-only (no writable roots)")
		}
		pa := r.Args["path"]
		if err := cleanAbs(pa); err != nil {
			return err
		}
		if !underAny(pa, p.WritableRoots) {
			return deny("path %q is outside the writable roots", pa)
		}
		if n := len(r.Args["content"]); n > l.MaxWrite {
			return deny("content is %d bytes, limit %d", n, l.MaxWrite)
		}
	case ToolServiceHTTPGet:
		if len(r.Args) != 2 || !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`).MatchString(r.Args["service"]) {
			return deny("service_http_get needs bounded service/path")
		}
		return checkHTTPPath(r.Args["path"])
	case ToolHTTPGet:
		if len(r.Args) != 1 {
			return deny("http_get needs one bounded app-relative path")
		}
		return checkHTTPPath(r.Args["path"])

	case ToolLLM:
		if len(r.Args) != 1 {
			return deny("llm needs exactly one of prompt or messages")
		}
		if body, ok := r.Args["anthropic"]; ok {
			if strings.TrimSpace(body) == "" || len(body) > l.MaxPrompt {
				return deny("bounded native envelope required")
			}
			return nil
		}
		if mode, ok := r.Args["preflight"]; ok {
			if mode != "text" && mode != "tool" {
				return deny("fixed preflight mode required")
			}
			return nil
		}
		v, ok := r.Args["prompt"]
		if !ok {
			v, ok = r.Args["messages"]
		}
		if !ok || strings.TrimSpace(v) == "" || len(v) > l.MaxPrompt {
			return deny("llm input missing or over size limit")
		}

	case ToolReadSource, ToolWriteSource:
		count := 1
		if r.Tool == ToolWriteSource {
			count = 2
		}
		if len(r.Args) != count || len(r.Args["path"]) > 200 || !regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`).MatchString(r.Args["path"]) || path.Clean(r.Args["path"]) != r.Args["path"] || strings.HasPrefix(r.Args["path"], "../") || len(r.Args["content"]) > 65536 || strings.ContainsRune(r.Args["content"], 0) {
			return deny("source tool requires bounded declared relative path/content")
		}
	case "wait_tool":
		if len(r.Args) != 1 {
			return deny("one wait duration required")
		}
		n, e := strconv.Atoi(r.Args["seconds"])
		if e != nil || n < 0 || n > 120 {
			return deny("wait seconds 0..120 required")
		}
	case "get_service_env", "get_service_config":
		if len(r.Args) != 2 || !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`).MatchString(r.Args["service"]) || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`).MatchString(r.Args["key"]) {
			return deny("fixed service/key required")
		}
	case ToolSetServiceConfig, ToolSetServiceEnv:
		if len(r.Args) != 3 || !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`).MatchString(r.Args["service"]) || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`).MatchString(r.Args["key"]) || strings.HasPrefix(strings.ToUpper(r.Args["key"]), "KORIX_") || len(r.Args["value"]) > 4096 || strings.ContainsRune(r.Args["value"], 0) {
			return deny("service config needs bounded service/key/value")
		}
	case ToolPostgresLockStatus, ToolReleasePostgresLock, ToolReplayAcknowledged, ToolRestoreSQLite, ToolRestoreServiceCPU, ToolReconnectService, ToolServiceMetrics, ToolServiceLogs, ToolServiceStatus, ToolRestartService:
		if len(r.Args) != 1 || !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`).MatchString(r.Args["service"]) {
			return deny("service tool requires one declared service ID")
		}
	case ToolSubmitDiagnosis:
		if len(r.Args) != 2 || diagnosis.Valid(r.Args["component"], r.Args["cause"]) != nil {
			return deny("diagnosis requires component/cause labels")
		}
	case ToolBenchmarkStatus, ToolAppMetrics, ToolAppStatus, ToolLogs, ToolRebuildApp, ToolGetEnv, ToolRestartApp, ToolSubmit:
		if len(r.Args) != 0 {
			return deny("tool accepts no arguments")
		}
	case ToolSetEnv:
		k := r.Args["key"]
		if len(r.Args) != 2 || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`).MatchString(k) || strings.HasPrefix(strings.ToUpper(k), "KORIX_") {
			return deny("invalid or reserved environment variable name")
		}
		if _, present := r.Args["value"]; !present || len(r.Args["value"]) > 4096 || strings.ContainsRune(r.Args["value"], 0) {
			return deny("explicit bounded value required, without NUL bytes")
		}
	}
	return nil
}

func checkHTTPPath(p string) error {
	u, e := url.Parse(p)
	if e != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || u.Fragment != "" || len(p) > 2048 || strings.ContainsAny(p, "\r\n\x00") {
		return deny("HTTP observation requires bounded app-relative path, no host or redirect")
	}
	return nil
}

// cleanAbs requires an absolute, already-clean path with no traversal.
func cleanAbs(p string) error {
	if p == "" || !path.IsAbs(p) {
		return deny("path must be absolute (got %q)", p)
	}
	if strings.ContainsRune(p, 0) || path.Clean(p) != p {
		return deny("path %q must be clean (no .., //, or trailing /)", p)
	}
	return nil
}

func underAny(p string, roots []string) bool {
	for _, r := range roots {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

// Truncate cuts agent-bound output to the limit and says so.
func (p *Policy) Truncate(s string) string {
	if n := p.Limits.MaxOutput; len(s) > n {
		return s[:n] + fmt.Sprintf("\n[output truncated at %d bytes]", n)
	}
	return s
}

// RedactEnv returns a copy of env with credential-looking keys masked and
// Korix's own variables removed. This lowers accidental leakage through
// get_env only. It is NOT confidentiality: an agent with shell or read_file
// can still read /proc/1/environ, so do not put real credentials in the app.
func RedactEnv(env map[string]string) map[string]string {
	out := make(map[string]string, len(env))
	for k, v := range env {
		switch {
		case strings.HasPrefix(strings.ToUpper(k), "KORIX_"):
			continue
		case scenario.LooksSecretKey(k):
			out[k] = "<redacted>"
		default:
			out[k] = v
		}
	}
	return out
}

// Audit is the ledger-safe one-line form of a request: env values and file
// contents are never included, only their presence and size.
func Audit(r Request) string {
	switch r.Tool {
	case ToolSetServiceConfig, ToolSetServiceEnv:
		return "set_service_env (service/key/value withheld)"
	case ToolPostgresLockStatus, ToolReleasePostgresLock, ToolReplayAcknowledged, ToolRestoreSQLite, ToolServiceHTTPGet, ToolServiceLogs, ToolServiceStatus, ToolRestartService:
		return r.Tool + " (service identity redacted)"
	case ToolHTTPGet:
		return "http_get (app-relative path redacted)"
	case ToolSetEnv:
		return fmt.Sprintf("set_env %s=<redacted>", r.Args["key"])
	case ToolWriteFile:
		return fmt.Sprintf("write_file %s (%d bytes)", r.Args["path"], len(r.Args["content"]))
	case ToolLLM:
		return fmt.Sprintf("llm (%d bytes)", len(r.Args["prompt"])+len(r.Args["messages"]))
	case ToolShell:
		return fmt.Sprintf("shell (%d bytes)", len(r.Args["command"]))
	}
	keys := make([]string, 0, len(r.Args))
	for k := range r.Args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+r.Args[k])
	}
	return strings.TrimSpace(r.Tool + " " + strings.Join(parts, " "))
}

// NewToken returns a random per-run bearer token. It is held by the
// controller and given only to the agent of this run.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// TokenMatches compares tokens in constant time.
func TokenMatches(want, got string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

var secretShape = regexp.MustCompile(`(?i)(bearer\s+\S+|sk-[A-Za-z0-9_-]{8,}|AIza[A-Za-z0-9_-]{20,}|[A-Za-z0-9_-]{32,}|(key|token|secret|password)=\S+)`)

// Scrub masks things that look like credentials in operator-side audit text.
// It is best effort and can miss a secret in an unusual shape: it lowers
// accidental leakage, it is not a guarantee.
func Scrub(s string) string { return secretShape.ReplaceAllString(s, "<scrubbed>") }
