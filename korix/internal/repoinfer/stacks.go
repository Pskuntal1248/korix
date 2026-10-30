package repoinfer

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	reExpose     = regexp.MustCompile(`(?im)^\s*EXPOSE\s+(\d+)`)
	reFrom       = regexp.MustCompile(`(?im)^\s*FROM\s+(\S+)`)
	reFlaskRoute = regexp.MustCompile(`@\w+\.route\(\s*["']([^"']*)["']`)
	reFlaskRun   = regexp.MustCompile(`app\.run\(`)
	reFlaskPort  = regexp.MustCompile(`app\.run\([^)]*port\s*=\s*(\d+)`)
	reNodeListen = regexp.MustCompile(`\.listen\(\s*(\d{2,5})`)
	reGoListen   = regexp.MustCompile(`ListenAndServe\(\s*"[^"]*:(\d{2,5})"`)
	reGoMain     = regexp.MustCompile(`(?m)^func main\(\)`)
	rePyVersion  = regexp.MustCompile(`^(\d+\.\d+)`)
	reRequiresPy = regexp.MustCompile(`requires-python\s*=\s*"[^0-9]*(\d+\.\d+)`)
	reCreateApp  = regexp.MustCompile(`def create_app\(`)
)

func firstDockerfile(s *scan) string {
	for _, f := range s.files {
		b := path.Base(f)
		if b == "Dockerfile" || b == "Containerfile" || strings.HasPrefix(b, "Dockerfile.") {
			return f
		}
	}
	return ""
}

// applyDockerfile handles the reuse route: the repository already carries a
// Dockerfile, so Korix inspects it instead of generating one. Inspection
// reads FROM/EXPOSE only; it does not validate that the build works.
func applyDockerfile(s *scan, p *Proposal) {
	df := firstDockerfile(s)
	if df == "" {
		return
	}
	p.Stack = "dockerfile"
	p.ExistingDockerfile = df
	content := s.text(df)
	if m := reFrom.FindStringSubmatch(content); m != nil {
		p.BaseImage = &Choice{Value: m[1], Certain: true, Evidence: []string{df + ": FROM " + m[1]}}
	}
	if m := reExpose.FindStringSubmatch(content); m != nil {
		p.Port = &Choice{Value: m[1], Certain: true, Evidence: []string{df + ": EXPOSE " + m[1]}}
	} else {
		addQ(p, "port", df+" has no EXPOSE line. Which port does the app listen on inside the container?", true)
	}
	if !strings.Contains(content, "CMD") && !strings.Contains(content, "ENTRYPOINT") {
		addQ(p, "start", df+" has no CMD or ENTRYPOINT. What starts the app?", true)
	}
	inspectDockerfile(df, content, p)
	proposeReadiness(s, p)
}

func applyPython(s *scan, p *Proposal) {
	var deps string
	var depEvidence []string
	for _, m := range []string{"requirements.txt", "pyproject.toml", "Pipfile"} {
		for _, f := range s.basenames(m) {
			deps += "\n" + strings.ToLower(s.text(f))
			depEvidence = append(depEvidence, f)
		}
	}
	pyFiles := s.byExt(".py")
	if deps == "" && len(pyFiles) == 0 {
		return
	}
	p.Stack = "python"
	framework := ""
	switch {
	case strings.Contains(deps, "flask"):
		framework = "flask"
	case strings.Contains(deps, "django"):
		framework = "django"
	case strings.Contains(deps, "fastapi"):
		framework = "fastapi"
	}
	if framework != "" {
		p.Stack = "python-" + framework
	}
	// Version evidence: .python-version, then runtime.txt, then requires-python.
	version, ev := "", ""
	for _, f := range s.basenames(".python-version") {
		if m := rePyVersion.FindString(strings.TrimSpace(s.text(f))); m != "" {
			version, ev = m, f
		}
	}
	if version == "" {
		for _, f := range s.basenames("runtime.txt") {
			if m := rePyVersion.FindString(strings.TrimSpace(strings.TrimPrefix(s.text(f), "python-"))); m != "" {
				version, ev = m, f
			}
		}
	}
	if version == "" {
		for _, f := range s.basenames("pyproject.toml") {
			if m := reRequiresPy.FindStringSubmatch(s.text(f)); m != nil {
				version, ev = m[1], f+" requires-python"
			}
		}
	}
	if version == "" {
		version = "3.12"
		addQ(p, "python-version", "No Python version pin found (.python-version, runtime.txt or requires-python). Which Python version should the image use?", false, "3.12", "3.13", "3.11")
	} else {
		_ = ev
	}
	imgEvidence := []string{}
	if ev != "" {
		imgEvidence = append(imgEvidence, ev)
	}
	p.BaseImage = &Choice{Value: "python:" + version + "-slim", Certain: ev != "", Evidence: imgEvidence}
	// Install step.
	for _, f := range s.basenames("requirements.txt") {
		p.Install = append(p.Install, []string{"pip", "install", "--no-cache-dir", "-r", "/app/" + f})
		p.InstallEvidence = append(p.InstallEvidence, f)
		break
	}
	if len(p.Install) == 0 {
		for _, f := range s.basenames("pyproject.toml") {
			p.Install = append(p.Install, []string{"pip", "install", "--no-cache-dir", "."})
			p.InstallEvidence = append(p.InstallEvidence, f)
			break
		}
	}
	// Start command per framework with entry evidence.
	switch framework {
	case "django":
		if mg := s.basenames("manage.py"); len(mg) > 0 {
			p.Command = []string{"python", "/app/" + mg[0], "runserver", "0.0.0.0:8000"}
			p.CommandEvidence = mg[:1]
			p.Port = &Choice{Value: "8000", Certain: false, Evidence: []string{"Django runserver default"}}
		}
	case "flask":
		entry := ""
		for _, cand := range []string{"app.py", "wsgi.py", "application.py", "main.py"} {
			if b := s.basenames(cand); len(b) > 0 {
				entry = b[0]
				break
			}
		}
		if entry == "" {
			if g := s.grep(reCreateApp, 3); len(g) > 0 {
				entry = strings.SplitN(g[0], ":", 2)[0]
				p.CommandEvidence = g[:1]
			}
		}
		if entry != "" {
			mod := strings.TrimSuffix(entry, ".py")
			p.Command = []string{"python", "-m", "flask", "--app", mod, "run", "--host", "0.0.0.0", "--port", "5000"}
			p.CommandEvidence = append(p.CommandEvidence, entry)
			port := "5000"
			portCertain := false
			portEv := []string{"Flask development default"}
			if g := s.grep(reFlaskPort, 1); len(g) > 0 {
				port = reFlaskPort.FindStringSubmatch(g[0])[1]
				portCertain, portEv = true, g
			}
			p.Port = &Choice{Value: port, Certain: portCertain, Evidence: portEv}
			for i, a := range p.Command {
				if a == "5000" {
					p.Command[i] = port
				}
			}
		} else {
			addQ(p, "entrypoint", "Flask is a dependency but no app.py/wsgi.py/create_app entry was found. Which module creates the Flask app?", true)
		}
	case "fastapi":
		entry := ""
		for _, cand := range []string{"main.py", "app.py"} {
			if b := s.basenames(cand); len(b) > 0 {
				entry = b[0]
				break
			}
		}
		if entry != "" {
			mod := strings.TrimSuffix(entry, ".py")
			p.Command = []string{"uvicorn", mod + ":app", "--host", "0.0.0.0", "--port", "8000"}
			p.CommandEvidence = []string{entry}
			p.Port = &Choice{Value: "8000", Certain: false, Evidence: []string{"uvicorn default"}}
		} else {
			addQ(p, "entrypoint", "FastAPI is a dependency but no main.py/app.py entry was found. Which module holds the ASGI app?", true)
		}
	default:
		if framework == "" {
			addQ(p, "framework", "Python project detected but no Flask/Django/FastAPI dependency. Which framework starts the app, and how?", true)
		}
	}
	proposeReadiness(s, p)
}

func applyNode(s *scan, p *Proposal) {
	pkgs := s.basenames("package.json")
	if len(pkgs) == 0 {
		return
	}
	p.Stack = "node"
	root := pkgs[0]
	p.BaseImage = &Choice{Value: "node:22-bookworm-slim", Certain: false, Evidence: []string{root}}
	if strings.Contains(s.text(root), `"engines"`) {
		p.BaseImage.Certain = false
		p.BaseImage.Evidence = append(p.BaseImage.Evidence, root+" engines field present; confirm major version")
	}
	if len(s.basenames("package-lock.json")) > 0 {
		p.Install = [][]string{{"npm", "ci"}}
		p.InstallEvidence = []string{"package-lock.json"}
	} else {
		p.Install = [][]string{{"npm", "install"}}
		p.InstallEvidence = []string{root + " (no lockfile)"}
	}
	if strings.Contains(s.text(root), `"start"`) {
		p.Command = []string{"npm", "start"}
		p.CommandEvidence = []string{root + ` scripts.start`}
	} else {
		addQ(p, "start", root+" has no scripts.start. What starts the app?", true)
	}
	if g := s.grep(reNodeListen, 1); len(g) > 0 {
		p.Port = &Choice{Value: reNodeListen.FindStringSubmatch(g[0])[1], Certain: true, Evidence: g}
	} else {
		p.Port = &Choice{Value: "3000", Certain: false, Evidence: []string{"common Node default; no listen() call found"}}
		addQ(p, "port", "No app.listen(PORT) call found. Which port does the app listen on?", false)
	}
	proposeReadiness(s, p)
}

func applyGo(s *scan, p *Proposal) {
	mods := s.basenames("go.mod")
	if len(mods) == 0 {
		return
	}
	mains := s.grep(reGoMain, 5)
	if len(mains) == 0 {
		return
	}
	p.Stack = "go"
	version := "1.26"
	for _, line := range strings.Split(s.text(mods[0]), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "go ") {
			version = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "go "))
		}
	}
	p.BaseImage = &Choice{Value: "golang:" + version + "-bookworm", Certain: true, Evidence: []string{mods[0] + " go " + version}}
	mainPkg := path.Dir(strings.SplitN(mains[0], ":", 2)[0])
	p.Install = [][]string{{"go", "build", "-o", "/app/server", "./" + mainPkg}}
	p.InstallEvidence = []string{mains[0]}
	p.Command = []string{"/app/server"}
	p.CommandEvidence = []string{mains[0]}
	if g := s.grep(reGoListen, 1); len(g) > 0 {
		p.Port = &Choice{Value: reGoListen.FindStringSubmatch(g[0])[1], Certain: true, Evidence: g}
	} else {
		addQ(p, "port", "No net/http ListenAndServe port found. Which port does the server listen on?", true)
	}
	if len(mains) > 1 {
		opts := []string{}
		for _, m := range mains {
			opts = append(opts, strings.SplitN(m, ":", 2)[0])
		}
		addQ(p, "main-package", "Multiple main packages found; the first was proposed. Which one builds the server?", false, opts...)
	}
	proposeReadiness(s, p)
}

// proposeReadiness prefers an observed root HTTP route; otherwise TCP on the
// proposed port. Both are marked by their evidence strength.
func proposeReadiness(s *scan, p *Proposal) {
	if g := s.grep(reFlaskRoute, 10); len(g) > 0 {
		for _, line := range g {
			m := reFlaskRoute.FindStringSubmatch(line)
			if m != nil && m[1] == "/" {
				p.ReadinessPath = &Choice{Value: "/", Certain: false, Evidence: []string{line + " (route exists; status not verified until baseline)"}}
				return
			}
		}
		p.ReadinessPath = &Choice{Value: reFlaskRoute.FindStringSubmatch(g[0])[1], Certain: false, Evidence: []string{g[0] + " (first discovered route; confirm it is safe to poll)"}}
		return
	}
	if p.Port != nil {
		p.ReadinessPath = &Choice{Value: "tcp:" + p.Port.Value, Certain: false, Evidence: []string{"no HTTP route discovered; TCP connect on proposed port"}}
	}
}

func dataHints(s *scan) DataHints {
	var d DataHints
	for _, f := range s.files {
		base := path.Base(f)
		lower := strings.ToLower(f)
		switch {
		case base == "schema.sql" || strings.HasSuffix(lower, "/schema.sql"):
			d.SchemaPaths = append(d.SchemaPaths, f)
		case strings.Contains(lower, "/migrations/") || strings.Contains(lower, "alembic") || strings.Contains(lower, "db/migrate"):
			d.MigrationDirs = append(d.MigrationDirs, path.Dir(f))
		case strings.HasSuffix(lower, ".sqlite") || strings.HasSuffix(lower, ".sqlite3") || strings.HasSuffix(lower, ".db"):
			d.SQLiteFiles = append(d.SQLiteFiles, f)
		case strings.HasPrefix(base, "seed") || strings.HasPrefix(base, "fixtures") || strings.Contains(lower, "/fixtures/"):
			d.SeedScripts = append(d.SeedScripts, f)
		}
	}
	for _, m := range []string{"requirements.txt", "pyproject.toml", "package.json"} {
		for _, f := range s.basenames(m) {
			t := strings.ToLower(s.text(f))
			for _, dep := range []string{"psycopg", "pg8000", "asyncpg", "\"pg\"", "postgres"} {
				if strings.Contains(t, dep) {
					d.PostgresDeps = append(d.PostgresDeps, fmt.Sprintf("%s: %s", f, strings.Trim(dep, "\"")))
				}
			}
		}
	}
	d.MigrationDirs = dedupe(d.MigrationDirs)
	return d
}

func faultTraits(s *scan, p *Proposal) []FaultTrait {
	var out []FaultTrait
	d := p.Data
	add := func(fault string, ev ...string) {
		if len(ev) > 0 {
			out = append(out, FaultTrait{Fault: fault, Evidence: ev})
		}
	}
	add("sqlite_table_loss", d.SQLiteFiles...)
	add("postgres_table_lock", d.PostgresDeps...)
	if len(d.SchemaPaths) > 0 || len(d.MigrationDirs) > 0 {
		add("config_key_missing", append(append([]string{}, d.SchemaPaths...), d.MigrationDirs...)...)
	}
	var cfgEv []string
	for _, f := range s.files {
		b := strings.ToLower(path.Base(f))
		if b == "config.py" || b == "settings.py" || b == ".env.example" || strings.HasSuffix(b, ".cfg") || strings.HasSuffix(b, ".ini") {
			cfgEv = append(cfgEv, f)
		}
	}
	add("config_failure", cfgEv...)
	if p.Stack != "" {
		add("process_kill", "single-container app; process_kill applies to any containerized process")
	}
	if len(s.byExt(".py", ".js", ".go")) > 0 {
		add("source_overlay", "source files present; source repair adapters exist for python/node/go")
	}
	return out
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

var (
	reSecretAssign = regexp.MustCompile(`(?im)^\s*(ENV|ARG)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	rePipeShell    = regexp.MustCompile(`(?i)(curl|wget)\b[^|]*\|\s*(sudo\s+)?(ba)?sh`)
	reRemoteAdd    = regexp.MustCompile(`(?im)^\s*ADD\s+https?://`)
	reVolume       = regexp.MustCompile(`(?im)^\s*VOLUME\b`)
	reUser         = regexp.MustCompile(`(?im)^\s*USER\s+\S+`)
)

var secretName = regexp.MustCompile(`(?i)KEY|TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|AUTH`)

// inspectDockerfile flags what makes a repository Dockerfile untrusted for
// an automatic build: credential-looking build values (blocking), remote
// ADD or curl-pipe-shell fetches, VOLUME state outside run control, and
// missing non-root USER. Presence of a Dockerfile is never trust.
func inspectDockerfile(df, content string, p *Proposal) {
	for _, line := range strings.Split(content, "\n") {
		t := strings.TrimSpace(line)
		if m := reSecretAssign.FindStringSubmatch(t); m != nil && secretName.MatchString(m[2]) {
			p.Warnings = append(p.Warnings, Warning{
				Issue:    "credential-looking " + m[1] + " value baked into the image; remove it or confirm it is a non-secret placeholder before any build",
				Evidence: df + ": " + t, Blocking: true,
			})
		}
		if rePipeShell.MatchString(t) {
			p.Warnings = append(p.Warnings, Warning{
				Issue:    "downloads and executes a remote script at build time; replace with a pinned, verifiable artifact",
				Evidence: df + ": " + t, Blocking: true,
			})
		}
		if reRemoteAdd.MatchString(t) {
			p.Warnings = append(p.Warnings, Warning{
				Issue:    "ADD from a remote URL without checksum verification",
				Evidence: df + ": " + t, Blocking: false,
			})
		}
		if reVolume.MatchString(t) {
			p.Warnings = append(p.Warnings, Warning{
				Issue:    "VOLUME creates state outside Korix run control; the run uses explicit ephemeral/run-volume state instead",
				Evidence: df + ": " + t, Blocking: false,
			})
		}
	}
	if !reUser.MatchString(content) {
		p.Warnings = append(p.Warnings, Warning{
			Issue:    "no USER instruction; the app runs as root inside the container",
			Evidence: df, Blocking: false,
		})
	}
}
