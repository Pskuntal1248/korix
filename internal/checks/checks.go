// Package checks runs the hidden verifications that decide whether an app
// recovered. Checks look at real app behavior (an HTTP response, a command
// result), never at what the agent says. The weighted compound result is
// adapted from SREGym's compound oracle; the sustain window is Korix's own.
package checks

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/jsonoracle"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Pskuntal1248/korix/internal/scenario"
)

// Result is the outcome of one check.
type Result struct {
	ID      string  `json:"id"`
	Passed  bool    `json:"passed"`
	Reason  string  `json:"reason,omitempty"` // stable code when failed
	Detail  string  `json:"detail,omitempty"`
	Weight  float64 `json:"weight"`
	Elapsed string  `json:"elapsed"`
}

// ReasonInfra marks a check that could not run because the environment failed.
const ReasonInfra = "infra_error"

// ReasonNotRunning marks a check that failed because the app is known to be
// stopped. It is an app result, not an environment failure.
const ReasonNotRunning = "app_not_running"

// Verdict is the combined outcome.
type Verdict struct {
	// Infra lists checks that could not be evaluated because the environment
	// failed (for example docker itself was unreachable). A verdict with Infra
	// set says nothing about the app and must not be graded.
	Infra   []string `json:"infra_errors,omitempty"`
	Passed  bool     `json:"passed"`
	Score   float64  `json:"score"` // 0..100, weighted
	Results []Result `json:"results"`
}

// Env is what a check needs from the running app.
type Env struct {
	Resolve func(string) (*Env, error) // declared run-owned services only; never a URL or host
	// BaseURL is the app's address as seen by the controller, not the agent.
	BaseURL string
	// Exec runs a command inside the target service. May be nil when no
	// command check is used.
	Exec func(ctx context.Context, cmd string) (exitCode int, out string, err error)
	// Client is the HTTP client; defaults to one with a short timeout.
	Client *http.Client
	// Stopped, when set, is asked before every check attempt. It reports
	// whether the app is known to be stopped (msg says its state). A stopped
	// app fails its checks as an app result (reason app_not_running) without
	// any HTTP attempt; an error means the state could not be determined and
	// is an infrastructure error, never an app result.
	Stopped func(ctx context.Context) (msg string, stopped bool, err error)
	// Poll is the interval between attempts while sustaining. Defaults 500ms.
	Poll time.Duration
}

func (e *Env) client() *http.Client {
	if e.Client != nil {
		return e.Client
	}
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (e *Env) poll() time.Duration {
	if e.Poll > 0 {
		return e.Poll
	}
	return 500 * time.Millisecond
}

// Once runs a single attempt of one check, with no sustain window.
func Once(ctx context.Context, env *Env, c scenario.Check) Result {
	start := time.Now()
	r := Result{ID: c.ID, Weight: weight(c)}
	reason, detail := attempt(ctx, env, c)
	if reason == "" && c.MaxElapsed.Duration > 0 && time.Since(start) > c.MaxElapsed.Duration {
		reason = "elapsed_exceeded"
		detail = "HTTP attempt exceeded declared elapsed bound"
	}
	r.Passed = reason == ""
	r.Reason, r.Detail = reason, detail
	r.Elapsed = time.Since(start).Round(time.Millisecond).String()
	return r
}

func weight(c scenario.Check) float64 {
	if c.Weight == 0 {
		return 1
	}
	return c.Weight
}

func attempt(ctx context.Context, env *Env, c scenario.Check) (reason, detail string) {
	if env == nil {
		return ReasonInfra, "check environment missing"
	}
	if c.Target != "" {
		if env.Resolve != nil {
			selected, e := env.Resolve(c.Target)
			if e != nil || selected == nil {
				return ReasonInfra, "declared check target unavailable"
			}
			env = selected
		} else if c.Target != "app" {
			return ReasonInfra, "check target unsupported"
		}
	}

	if env.Stopped != nil {
		msg, stopped, err := env.Stopped(ctx)
		if err != nil {
			return ReasonInfra, "could not determine app state: " + err.Error()
		}
		if stopped {
			return ReasonNotRunning, msg
		}
	}
	switch c.Type {
	case scenario.CheckHTTP:
		want := c.Status
		if want == 0 {
			want = 200
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(env.BaseURL, "/")+c.Path, nil)
		if err != nil {
			return "bad_request", err.Error()
		}
		resp, err := env.client().Do(req)
		if err != nil {
			return "unreachable", err.Error()
		}
		defer resp.Body.Close()
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
		if readErr != nil {
			return "body_unreadable", "HTTP response body could not be fully read"
		}
		if len(body) > 1<<20 {
			return "body_oversized", "HTTP response exceeds evidence bound"
		}
		if resp.StatusCode != want {
			return "wrong_status", fmt.Sprintf("got %d, want %d", resp.StatusCode, want)
		}
		if c.JSONEquals != "" {
			if e := jsonoracle.Exact(c.JSONEquals, string(body)); e != nil {
				return "json_mismatch", "strict JSON content differs or invalid"
			}
		}
		if r := c.JSONRecords; r != nil {
			if e := jsonoracle.Records(r.Expected, string(body), r.Keys, r.AllowAdditional); e != nil {
				return "records_mismatch", "stable records missing, changed, duplicated or invalid"
			}
		}
		if c.Body != "" && !strings.Contains(string(body), c.Body) {
			return "body_mismatch", "response does not contain the required value"
		}
		return "", ""
	case scenario.CheckCommand:
		if env.Exec == nil {
			return "no_exec", "this environment cannot run command checks"
		}
		code, out, err := env.Exec(ctx, c.Run)
		if err != nil {
			// An error here means the exec transport failed, not that the
			// command returned non-zero (that is code != 0 below).
			return ReasonInfra, err.Error()
		}
		if code != 0 {
			return "nonzero_exit", fmt.Sprintf("exit %d: %s", code, truncate(out, 200))
		}
		return "", ""
	}
	return "unknown_check", string(c.Type)
}

// Run evaluates one check. When the check has a sustain window it must keep
// passing for that long; the first failure after it first passes restarts the
// window. It stops when ctx ends.
func Run(ctx context.Context, env *Env, c scenario.Check) Result {
	if c.Sustain.Duration <= 0 {
		return Once(ctx, env, c)
	}
	start := time.Now()
	var passingSince time.Time
	var last Result
	for {
		last = Once(ctx, env, c)
		now := time.Now()
		// An unknown infrastructure observation is not a recoverable app flap.
		// Preserve it for the runner's unscored attribution instead of polling until
		// later success erases the evidence gap.
		if last.Reason == ReasonInfra {
			last.Elapsed = now.Sub(start).Round(time.Millisecond).String()
			return last
		}
		if last.Passed {
			if passingSince.IsZero() {
				passingSince = now
			}
			if now.Sub(passingSince) >= c.Sustain.Duration {
				last.Elapsed = now.Sub(start).Round(time.Millisecond).String()
				return last
			}
		} else {
			passingSince = time.Time{}
		}
		select {
		case <-ctx.Done():
			if last.Passed {
				last.Passed, last.Reason = false, "sustain_not_reached"
				last.Detail = fmt.Sprintf("passed but not for the full %s", c.Sustain.Duration)
			}
			last.Elapsed = time.Since(start).Round(time.Millisecond).String()
			return last
		case <-time.After(env.poll()):
		}
	}
}

// Evaluate runs every check and combines them. The verdict passes only if
// every check passes; Score is the weighted share that passed.
func Evaluate(ctx context.Context, env *Env, cs []scenario.Check) Verdict {
	return evaluate(ctx, env, cs, Run)
}

// EvaluateOnce is Evaluate with every sustain window ignored: one attempt per
// check. It answers "is anything failing right now", which is what noticing a
// fault needs. A sustained check on a broken app would otherwise keep retrying
// until the caller's deadline, and the caller could not tell that apart from
// its own timeout.
func EvaluateOnce(ctx context.Context, env *Env, cs []scenario.Check) Verdict {
	return evaluate(ctx, env, cs, Once)
}

func evaluate(ctx context.Context, env *Env, cs []scenario.Check, run func(context.Context, *Env, scenario.Check) Result) Verdict {
	v := Verdict{Passed: true}
	var total, got float64
	for _, c := range cs {
		r := run(ctx, env, c)
		total += r.Weight
		if r.Passed {
			got += r.Weight
		} else {
			v.Passed = false
		}
		if r.Reason == ReasonInfra {
			v.Infra = append(v.Infra, r.ID+": "+r.Detail)
		}
		v.Results = append(v.Results, r)
	}
	if total > 0 {
		v.Score = got / total * 100
	}
	if len(cs) == 0 {
		v.Passed = false
	}
	return v
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
