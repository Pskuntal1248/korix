# Korix

Test whether an AI agent can fix your broken app, or how well your app survives
faults on its own.

Status: early. This repository holds the scenario contract, validator, planner,
run lifecycle and check engine. **There is no Docker backend yet, so `korix run`
does not work.** Nothing here has been run against real containers.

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
| `internal/dockerbackend` (Backend over docker CLI: image or build, process_kill: crash by default, or graceful timed stop) | Unit tested with a fake docker. The earlier `kill 1` version passed `make docker-smoke` and `make docker-live` on the user's Docker Desktop after a fixture fix (user-reported). **The current host-side `docker kill` / `docker stop` versions have not run on real Docker.** `make docker-live` is the live check. Compose and other fault types are refused |
| Fault recipes (network block, config, source overlay...) | **Not built** (names are accepted by the validator only) |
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
