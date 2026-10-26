# Korix

Test whether an AI agent can fix your broken app, or how well your app survives
faults on its own.

Status: early. This repository holds the scenario contract, validator, planner,
run lifecycle, check engine, a Docker backend and `korix run` for resilience
mode (no agent). Agent modes cannot run yet. Real-Docker evidence is limited to
what the table below states; the rest is unit tested with a fake docker.

Schema fields and names are provisional. A mode or fault type being accepted by
the validator does not mean the engine can run it yet.

## Modes (one shared engine)

| Mode | What it does |
| --- | --- |
| `incident_library` | Inject a fault from a postmortem-based library, let an agent repair, verify. Library not built yet. |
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
| `korix run` (resilience mode only) | Wired and tested with a fake backend (exit codes, `result.json`, ledger). **Not run on real Docker.** Agent modes are refused. Expected for `examples/resilience.yaml` (prediction, unrun): exit 1, app/checks_failed, fault manifested, since nginx is not restarted |
| `internal/gateway` (tool allowlist, path and size checks, env redaction, audit, per-run token) | Pure code with unit tests. **Not connected to anything**: no gateway server, no agent runtime. Design in `docs/agent-runtime.md` |
| Other fault recipes (network block, source overlay, resource limit, dependency down) | **Not built** (names are accepted by the validator only). Compose is refused. App root is read-only; scenarios declare `app.writable_paths` as tmpfs (decisions.md). Unrun on real Docker for nginx |
| Incident library | **Not built** (`incident_library` mode refuses to run) |
| Python agent side | **Not built** |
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
