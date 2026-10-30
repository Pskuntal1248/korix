package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/admission"
	"github.com/Pskuntal1248/korix/internal/execution"
	"github.com/Pskuntal1248/korix/internal/ledger"
	"github.com/Pskuntal1248/korix/internal/localapi"
	"github.com/Pskuntal1248/korix/internal/modelcatalog"
	"github.com/Pskuntal1248/korix/internal/runstore"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Operator config selects trusted local projects, never a browser request path.
type serverConfig struct {
	Projects    []serverProject    `json:"projects,omitempty"`
	Experiments []serverExperiment `json:"experiments"`
}
type serverExperiment struct {
	ID       string `json:"id"`
	Project  string `json:"project"`
	Scenario string `json:"scenario"`
	Policy   string `json:"runtime_policy,omitempty"`
}

func loadServerConfig(path string) (serverConfig, error) {
	var c serverConfig
	f, e := os.Open(path)
	if e != nil {
		return c, e
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 1<<20))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&c); e != nil {
		return c, e
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return c, errors.New("one server config required")
	}
	seen := map[string]bool{}
	base, e := filepath.Abs(filepath.Dir(path))
	if e != nil {
		return c, e
	}
	for i := range c.Experiments {
		x := &c.Experiments[i]
		if x.ID == "" || seen[x.ID] || strings.ContainsAny(x.ID, "/\\\n\r") {
			return c, errors.New("unique simple experiment IDs required")
		}
		seen[x.ID] = true
		for _, p := range []*string{&x.Project, &x.Scenario, &x.Policy} {
			if *p != "" && !filepath.IsAbs(*p) {
				*p = filepath.Join(base, *p)
			}
		}
		s, e := scenario.Load(x.Scenario)
		if e != nil {
			return c, e
		}
		if e = s.Validate(); e != nil {
			return c, e
		}
		if e = s.CheckPaths(x.Project); e != nil {
			return c, e
		}
		if s.Agent != nil && s.Agent.LLM != nil {
			return c, errors.New("local API model execution not enabled yet; use reviewed CLI with explicit cost/privacy authorization")
		}
		if s.Mode == scenario.ModeBenchmark {
			return c, errors.New("benchmark execution unavailable")
		}
		if _, e = admission.Compile(s, x.Project, x.Policy); e != nil {
			return c, e
		}
		if s.App.Compose != nil && x.Policy == "" {
			return c, errors.New("graph experiment needs runtime policy")
		}
	}

	for i := range c.Projects {
		x := &c.Projects[i]
		if x.ID == "" || seen[x.ID] || strings.ContainsAny(x.ID, "/\\\n\r") {
			return c, errors.New("unique project IDs required")
		}
		seen[x.ID] = true
		for _, p := range []*string{&x.Project, &x.Policy} {
			if *p != "" && !filepath.IsAbs(*p) {
				*p = filepath.Join(base, *p)
			}
		}
		if grant := x.ModelApproval; grant != nil {
			if !filepath.IsAbs(grant.EnvFile) {
				grant.EnvFile = filepath.Join(base, grant.EnvFile)
			}
			if grant.ProjectID != x.ID {
				return c, errors.New("model approval project mismatch")
			}
			if e := grant.validate(time.Now()); e != nil {
				return c, e
			}
		}
		st, e := os.Lstat(x.Project)
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return c, errors.New("project must be real directory")
		}
		if x.Policy != "" {
			if _, e = admission.LoadPolicy(x.Policy); e != nil {
				return c, e
			}
		}
	}
	grantIDs := map[string]bool{}
	for _, x := range c.Projects {
		if x.ModelApproval != nil {
			if grantIDs[x.ModelApproval.ID] {
				return c, errors.New("duplicate model approval ID")
			}
			grantIDs[x.ModelApproval.ID] = true
			for _, target := range c.Experiments {
				s, e := scenario.Load(target.Scenario)
				if e != nil {
					return c, e
				}
				if s.App.Compose != nil {
					return c, errors.New("first-run model approval cannot mix with graph experiments; use a separate private server config")
				}
				if e = checkOutputIsolation(s, target.Project, x.ModelApproval.EnvFile); e != nil {
					return c, errors.New("model credential file must be outside all experiment build contexts")
				}
			}
			for _, target := range c.Projects {
				whole := &scenario.Scenario{App: scenario.App{Build: &scenario.Build{Context: "."}}}
				if e := checkOutputIsolation(whole, target.Project, x.ModelApproval.EnvFile); e != nil {
					return c, errors.New("model credential file must be outside all app project trees")
				}
			}
		}
	}
	return c, nil
}
func serveCmd(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(errw)
	config := fs.String("config", "", "operator experiment allowlist JSON")
	history := fs.String("history", "", "private durable history directory outside build contexts")
	tokenFile := fs.String("token-file", "", "private file for generated local authorization token (must not exist)")
	addr := fs.String("listen", "127.0.0.1:8080", "loopback listener only")
	origin := fs.String("origin", "", "exact frontend origin allowed, optional")
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *config == "" || *history == "" || *tokenFile == "" || fs.NArg() != 0 {
		fmt.Fprintln(errw, "serve requires --config --history --token-file")
		return 2
	}
	host, _, e := net.SplitHostPort(*addr)
	if e != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		fmt.Fprintln(errw, "server must bind explicit loopback IP")
		return 2
	}
	c, e := loadServerConfig(*config)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	// Refuse private history/token placement in ANY configured build context.
	for _, x := range c.Experiments {
		s, _ := scenario.Load(x.Scenario)
		for _, dest := range []string{*history, *tokenFile} {
			// Keep ALL private service artifacts outside selected project trees, not
			// just currently detected contexts. No imports can accidentally COPY them.
			whole := *s
			whole.App = scenario.App{Build: &scenario.Build{Context: "."}}
			if e = checkOutputIsolation(&whole, x.Project, dest); e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
			if e = checkOutputIsolation(s, x.Project, dest); e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
		}
	}
	for _, x := range c.Projects {
		for _, dest := range []string{*history, *tokenFile} {
			whole := &scenario.Scenario{App: scenario.App{Build: &scenario.Build{Context: "."}}}
			if e = checkOutputIsolation(whole, x.Project, dest); e != nil {
				fmt.Fprintln(errw, e)
				return 3
			}
		}
	}
	store, e := runstore.Open(*history)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	defer store.Close()
	svc, e := execution.New(store)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	svc.InspectRuntime = inspectAPIRuntime
	token := make([]byte, 32)
	if _, e = rand.Read(token); e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	f, e := os.OpenFile(*tokenFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	_, e = f.WriteString(hex.EncodeToString(token))
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	ln, e := net.Listen("tcp", *addr)
	if e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	defer ln.Close()
	api := &localapi.Server{Catalog: &modelcatalog.Cache{Adapter: modelcatalog.OpenRouter{}}, Service: svc, Token: hex.EncodeToString(token), Host: ln.Addr().String(), Origin: *origin, Experiments: []localapi.Experiment{}, Execute: map[string]execution.Execute{}}
	for _, x := range c.Experiments {
		x := x
		s, _ := scenario.Load(x.Scenario)
		api.Experiments = append(api.Experiments, localapi.Experiment{ID: x.ID, Name: s.Metadata.Name, Mode: string(s.Mode), Available: true})
		scenarioBytes, _ := os.ReadFile(x.Scenario)
		scenarioHash := sha256.Sum256(scenarioBytes)
		policyBytes, _ := os.ReadFile(x.Policy)
		policyHash := sha256.Sum256(policyBytes)
		api.Execute[x.ID] = func(ctx context.Context, id, dir string, emit execution.Emit) (json.RawMessage, error) {
			now, e := os.ReadFile(x.Scenario)
			if e != nil || sha256.Sum256(now) != scenarioHash {
				return nil, errors.New("configured scenario changed; restart after operator review")
			}
			if x.Policy != "" {
				now, e = os.ReadFile(x.Policy)
				if e != nil || sha256.Sum256(now) != policyHash {
					return nil, errors.New("runtime policy changed; restart after operator review")
				}
			}
			args := []string{"--project", x.Project, "--out", dir}
			if x.Policy != "" {
				args = append(args, "--runtime-policy", x.Policy)
			}
			args = append(args, x.Scenario)
			// Do not return raw stderr/logs to the browser. They can contain project
			// secrets and untrusted terminal sequences. Safe phase events only for now.
			code := runCommand(ctx, args, io.Discard, io.Discard, id, func(r ledger.Record) error {
				return emit("phase."+map[string]string{"start": "started", "end": "ended", "sample": "sample"}[r.Event], r)
			})
			b, e := execution.ResultFile(dir)
			if e != nil {
				return nil, e
			}
			if code == 3 {
				return b, errors.New("engine run unscored")
			}
			return b, nil
		}
	}
	if e = configureOnboarding(api, c.Projects, *history); e != nil {
		fmt.Fprintln(errw, e)
		return 3
	}
	server := &http.Server{Handler: api, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		_ = api.Shutdown(shutdown)
		_ = server.Shutdown(shutdown)
	}()
	fmt.Fprintf(out, "Korix local API listening at http://%s; authorization token saved privately (not printed).\n", ln.Addr())
	if e = server.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
		fmt.Fprintln(errw, e)
		return 3
	}
	return 0
}
