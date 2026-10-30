# Korix

Test whether an AI agent can fix your broken app, or how well your app survives
faults on its own.

Status: early. Korix has the scenario validator/planner, shared lifecycle,
Docker image/build backend, restricted agent channel and native-tool Python /
LangGraph reference agent. Incident-library execution now compiles one authored,
versioned configuration-failure pattern with explicit app binding. See
[incident-library limits and evidence](docs/incident-library.md). New native
model/incident wiring is fake-provider/backend tested, not real-model verified.
Earlier scripted-container and Docker lifecycle checks were run on the user's
machine; those are not proof of the new path or general application import.
Compose, database setup, broad incident parity and benchmarking remain open.

Schema fields and names are provisional. A mode or fault type being accepted by
the validator does not mean the engine can run it yet.

## Modes (one shared engine)

| Mode | What it does |
| --- | --- |
| `incident_library` | Inject a fault from a postmortem-based library, let an agent repair, verify. One authored configuration pattern; explicit compatibility binding required. |
| `custom_fault` | Your app plus faults you define in YAML. |
| `benchmark` | Several agent variants (models, settings) under identical conditions, optional no-agent control. |
| `resilience` | Faults with no agent, to measure the app's own recovery. |

## What exists

| Piece | State |
| --- | --- |
| Scenario schema, parser, validator | Implemented, provisional (`docs/scenario-schema.md`) |
| `korix plan` | Implemented |
| Run lifecycle, failure classes, phase ledger | Implemented; tested only against a test double, not Docker |
| HTTP and command checks, sustain, weighting | Implemented; command checks need a backend |
| `internal/dockercli` (docker argv builders, run-label scoping, output parsing) | Implemented and unit tested with a fake exec and synthetic output; **never run against a real Docker daemon** |
| `make docker-smoke` (Docker capability smoke) | Written; script logic tested against a fake docker; **not yet run on real Docker**. It is not a Korix backend test |
| `internal/dockerbackend` process_kill (crash default via host-side `docker kill`, graceful via `docker stop`) and exec classification on a stopped container | **User-run on real Docker (Docker Desktop, macOS) at commit b1a9484: both live tests passed** (crash exit 137, graceful with the image's SIGTERM exit 143). Covers that fixture and those paths, not other images, not forced-escalation detection, not an agent |
| `config_failure` with `source: env` (recreate from base spec), `Backend.Reset`, stopped-state checks (`app_not_running`) | Unit tested with a fake docker. Two live tests exist (`make docker-live`, config fixture) and have **not run on real Docker**. Reset restores configuration only, not fresh-state isolation. `source: file` is refused |
| `korix run` resilience (no agent) | **User-run on real Docker (Docker Desktop, macOS), full CLI, nginx:1.27 example: baseline passed, crash applied (exit 137), fault manifested, FAILED app/checks_failed, exit 1** (the correct finding for an app with no restart policy). Covers that path at that revision only |
| Agent control plane: `gateway.Server` (get_env, set_env, submit; default-deny env view), `Backend.Env/SetEnv` (current-config), `AgentRunArgs` (locked-down agent container), `agenthost.StreamHost` (stdin/stdout pipe, no network), `korix run` for `custom_fault` with a containerised agent | Earlier scripted path checked on user Docker; current native-tool changes are fake tested only. `test/agent-e2e` holds a scripted (no model) agent run meant as the first real check of plumbing and container flags, not of agent quality. Other tools (shell, files, restart_app) not built. See `docs/agent-runtime.md` |
| Other fault recipes (network block, source overlay, resource limit, dependency down) | **Not built** (names are accepted by the validator only). Compose is refused. App root is read-only; scenarios declare `app.writable_paths` as tmpfs (decisions.md). Unrun on real Docker for nginx |
| Incident library | One authored pattern, version/binding compiler and private provenance manifest. Fake-backed integration only; see `docs/incident-library.md`. |
| Python agent SDK and agents that need network (model APIs) | **Not built**; needs an egress decision |
| Benchmark runs and comparison reports | **Not built** (plan expands runs; nothing executes them) |
| SREGym baseline run | **Not run** (needs Docker + Kubernetes) |

## Try it

```
make check                              # gofmt, vet, race tests, build
./bin/korix validate examples/custom-fault.yaml
./bin/korix plan examples/benchmark.yaml
```

Layout: `cmd/korix` (CLI), `internal/scenario` (schema, validation),
`internal/plan`, `internal/runner` (lifecycle, Backend/Agent interfaces),
`internal/checks`, `internal/failure`, `internal/ledger`.

## Design points

- Checks are hidden and look at real behavior (HTTP responses, commands), not at
  what the agent says.
- Every check must pass on the healthy app before the fault is injected.
- Failures are attributed to environment, agent or app; environment failures are
  not scored.
- Teardown runs on every normal return, timeout and cancel. It cannot run if the
  process or host dies, so a real backend must label what it creates.
- The backend must confirm each injection took hold; an unconfirmed injection is
  an unscored environment failure. After that, agent modes wait for at least one
  check to fail (weak unless a fault sets `expect`; see `docs/scenario-schema.md`). A fault with no
  effect is an unscored environment problem, not an agent pass. Resilience mode
  records it as a finding instead.
- Scenario files reject YAML anchors/aliases, unknown fields and duplicate keys.
  `validate --project DIR` also resolves symlinks to keep referenced files inside
  the project. Credentials go in as `${NAME}` references; the literal-secret
  screen is best-effort, not credential protection.
- Command checks must run inside the target service's sandbox, never on the host.
- Secrets never go in scenario files.

See `NOTICE` for how SREGym informed the design.

## Bounded fresh-run comparisons

`korix compare --plan --project test/agent-e2e examples/comparison.json` compiles
an inspectable experiment. `--out` runs supported no-model variants through the
same engine with fresh deployments and optional controls. Model execution is
blocked pending the whole-comparison approval contract. Declaration equality
is not pinned source/image/data reproducibility. See [comparison docs](docs/comparison.md).

PostgreSQL: [bounded graph adapter and evidence limits](docs/postgres-compatibility.md).

## Combined native-client continuation

Start with `docs/native-clients-operator-test.md` and
`docs/stratus-source-map.md`. Stratus is the default offline native package
selector; official Claude Code is explicit. This is the source-led Docker
adaptation, not Kubernetes or unrestricted shell support. No financial allowance
is implicit. Native real-provider and user-host Docker acceptance remain to be
run by the operator; local validation used scripted providers and an isolated
actual Claude executable. Do not reuse old paid-run scripts as authorization.

For an existing checkout use `python3 handoff/apply.py --repo /your/korix` to
preview the preserving update. Add `--apply` only after reviewing. Any local edit
to a changed path stops before writes, preserving your work; unrelated files are
not touched. A clean full tree is also included. The earlier delivered Drive
archive is unchanged. No vendor Claude binary, provider key or generated paid
grant is included.
