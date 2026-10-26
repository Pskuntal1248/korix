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

## Try it

```
go build -o korix ./cmd/korix
./korix validate examples/custom-fault.yaml
./korix plan examples/benchmark.yaml
go test -race ./...
```

## Design points

- Checks are hidden and look at real behavior (HTTP responses, commands), not at
  what the agent says.
- Every check must pass on the healthy app before the fault is injected.
- Failures are attributed to environment, agent or app; environment failures are
  not scored.
- Teardown runs on every normal return, timeout and cancel. It cannot run if the
  process or host dies, so a real backend must label what it creates.
- After injecting a fault, agent modes wait for at least one check to fail. A
  fault with no effect is an unscored environment problem, not an agent pass.
- Scenario files reject YAML anchors/aliases, unknown fields and duplicate keys.
  `validate --project DIR` also resolves symlinks to keep referenced files inside
  the project. Credentials go in as `${NAME}` references; the literal-secret
  screen is best-effort, not credential protection.
- Command checks must run inside the target service's sandbox, never on the host.
- Secrets never go in scenario files.

See `NOTICE` for how SREGym informed the design.
