# Scenario schema (`korix/v1alpha1`)

Status: **provisional**. The validator is the source of truth for what a file
may contain; this page explains why. `v1alpha1` may change without notice. A
breaking change bumps the version string, and the validator rejects any other
version, so an old file fails loudly instead of being misread.

Accepting a value is not the same as being able to run it. See the status table
in the README.

## Sections

| Section | Purpose |
| --- | --- |
| `metadata` | Name (lowercase, digits, dashes). |
| `mode` | `incident_library`, `custom_fault`, `benchmark` or `resilience`. |
| `app` | Exactly one of `build`, `compose` or `image`; `health` probe; optional `data` (only when the app needs schema or fixtures). |
| `faults` | Injection steps: `id`, `type`, `target` service, optional `at` delay, optional `expect` (check IDs that must fail), per-type `params`. |
| `incident` | Library reference; only in `incident_library` mode, which defines the faults. |
| `agent` | Runtime, entrypoint, tool allowlist (must include `submit`). Absent in `resilience`. |
| `benchmark` | Variants (at least 2), repeats, optional no-agent `control`. |
| `checks` | Hidden verifications: `http` or `command`, optional `weight` and `sustain`. |
| `limits` | Per-phase timeouts: `setup`, `agent`, `manifest`, `grade`, `teardown`. |

## Rules worth knowing

- Unknown fields, duplicate keys, YAML anchors/aliases and multi-document files
  are errors.
- File paths must be relative and inside the project. `validate --project DIR`
  also resolves symlinks and checks the files exist.
- Credentials are never literals in the file. Use `${NAME}`; the controller
  resolves it from its own environment. The literal-credential screen is
  best-effort.
- Command checks run inside the target service's sandbox, never on the host.

## process_kill

`params.mode` is optional and defaults to `crash`. The effective mode is always
recorded in the injection evidence, marked "(default)" when omitted.

| mode | what the Docker backend does |
| --- | --- |
| `crash` (default) | `docker kill --signal KILL` from the host: an immediate hard crash. SIGKILL is forced by the kernel when sent from outside the container, so it works for any image and needs no shell inside it. |
| `graceful` | `docker stop --time <grace>`: Docker sends the container's configured stop signal (the image's `STOPSIGNAL`, else SIGTERM), waits `params.grace` (default 10s, 1s to 120s), then SIGKILLs. Korix does not override the image's signal; the evidence records the effective one. |

Graceful evidence lists measured facts only (signal, grace, elapsed, final
status and exit code). Whether the app exited by itself or was force-killed is
not determined: exit 137 can come from other kills, and timing only suggests.
A fault is `Applied` only if the container is confirmed stopped by inspection.

Why crash is the default: Docker's `kill`, Pumba and Chaos Mesh's `pod-kill`
(grace period 0) are immediate kills by default, and SREGym's own pod deletions
use `grace_period_seconds=0`. Crash cannot be defeated by an app that ignores
SIGTERM as PID 1 (`pid_namespaces(7)`), which a real-Docker run exposed.

## config_failure

Changes one setting so the app misbehaves. Params: `key`, `value` (required),
`source` (`env` or `file`), `file` (required for `file`, not allowed for `env`).
When `source` is omitted it is `file` if `file` is set, else `env`; the plan
shows the effective source with "(default)".

Status: the Docker backend implements `source: env` (recreate from the base
spec, `Backend.Reset`) with fake-docker unit tests and a two live
tests (`TestLiveConfigFaultBrokenThenRestored`, `TestLiveConfigFaultThatStopsTheApp`,
using test/docker-smoke/configfixture) that have NOT been run on real Docker yet.
They cover: healthy baseline, bad setting confirmed by a raw `docker inspect`,
the app failing its checks as an app result (404 while running; stopped app
reported as `app_not_running` from docker state), Reset, healthy on the
current address.
`source: file` is refused. Contract:

- Applied means the requested change is proven, for env by `docker inspect`
  showing exactly `key=value` in the app container's `Config.Env`. It does not
  mean the app is running: a bad config can legitimately stop the app from
  starting. Whether checks then fail is the manifestation finding, and Docker
  or inspect errors are infrastructure errors. The three stay separate.
- Env is fixed at container creation, so the Docker recipe recreates the app
  container from the base spec with one override. Restoring the base spec
  restores configuration only. It does not give fresh data or app state, and
  it is not benchmark isolation or a comparable fresh trial.
- A stopped app has no address. `checks.Env.Stopped` asks docker for the
  state before each check; stopped fails the check with reason
  `app_not_running` (an app result), and a failed state lookup is an
  infrastructure error. Residual race: the state can change right after the
  answer, in which case the check fails as `unreachable` (still an app result).
  If the app exits between the post-recreate inspect and the port lookup, the
  state is re-read: stopped is an app state, still running is infrastructure.
- A recreated container can get a new published port. The refreshed base URL
  must reach the checks and the agent context.
- A teardown failure is recorded as `cleanup_error` next to the original
  failure and makes the run unscored.

- Sensitive output: config values can be credentials. The plan prints the key
  and `<redacted>` for the value, and injection evidence must state only that
  the key matched the requested value. The comparison itself is exact and
  internal (`dockercli.EnvEquals`). The scenario file still holds the value in
  plain text, so do not put real credentials in it.
- The value is passed to `docker run -e`, so it is visible in the host process
  list and in `docker inspect` of the container. Redaction covers Korix output
  only; do not use real credentials as fault values.
- `source: file` stays refused by the Docker backend until it is supported.
  A valid schema value is not a capability.
- Runner contract: `Backend.CheckEnv` is called for every evaluation and must
  return the current address after an inject (tested with a fake that moves
  the app). The agent context does not exist yet (`korix run` is not built), so
  the refreshed URL reaching the agent is still open.

Pure-Go pieces that exist now: `dockercli.ParseEnv`, `dockercli.WithEnv`, `dockercli.EnvEquals`,
`Fault.ConfigSource`. All unit tested only.

## Run phases

`setup` -> `baseline` -> `inject` -> `manifest` -> `agent` (or observe) ->
`grade` -> `teardown`.

- **baseline**: the app is healthy and every check passes before the fault.
- **inject**: the backend must confirm each fault actually took hold, by a means
  independent of the checks. An unconfirmed injection is an unscored
  environment failure in every mode, so a no-op injector can never look like a
  resilient app.
- **manifest**: waits until the fault shows. With `expect` on any fault, every
  listed check must be failing (an unrelated failure does not count). Without
  `expect`, any failing check counts, which is a weak signal: it proves the app
  changed, not that the intended symptom appeared. `expect` names check IDs, so
  it only describes symptoms the checks can see. In agent modes, no
  failing check ends the run unscored. In `resilience` mode it is recorded as
  `fault_manifested=false`, which is a valid finding because injection was
  confirmed.
- **teardown**: runs on every normal return, timeout and cancel. It cannot run
  if the process or host dies; a real backend must label what it creates.

## Failure classes

`environment` (not scored), `agent`, `app`, `unknown`. Reason codes such as
`agent_timeout`, `baseline_check_failed`, `injection_not_applied` and
`fault_not_manifested` are stable and safe to aggregate on.

## Hidden preservation invariants

Optional top-level `preserve: [check-id]` selects hidden HTTP checks that must
already pass at baseline, remain valid in the fault-stage verdict, and pass
at repair grading. They must be disjoint from `faults[].expect` or
`incident.expectedCheck`. Unknown/duplicate IDs and command checks are rejected.
A declared preserved invariant broken by the fault makes the scenario unscored
before agent execution. A repair that breaks it fails even if the symptom
endpoint recovers. Results include `preservation` alongside baseline,
fault_verdict and final verdict, selected from the same phase observations.
This is stage-boundary evidence, not continuous load or proof of no transient
outages during repair; an allowed container recreation may interrupt service.
The shared runner applies this contract across all runnable modes. Benchmark
orchestration remains unsupported, not enabled by adding this field.

## Bounded stage workload

Optional `workload: {checks: [id], samples: 3, interval: 1s}` selects hidden
HTTP checks for baseline and post-repair samples. See [semantics and bounds](workload.md).
This is stage measurement, not continuous traffic or general code correctness.

Hidden HTTP checks additionally accept `jsonEquals: '<JSON>'` or
`jsonRecords: {keys: [id], expected: '<object-array JSON>', allowAdditional: true}`.
Choose one of these or bodyContains. See [independent structured data checks](independent-data-checks.md)
for strict identities, precision, duplicates and evidence bounds.


Graph config repair: `agent.serviceEnvKeys` maps explicitly allowed service IDs
to unique non-secret writable environment names. `set_service_env` requires this
map in addition to `allowedServices` and the tool allowlist; it grants no reads.
See [service tools](service-tools.md). Missing scope fails admission/validation.

## Repair stability

Optional `stability: {samples: 3, interval: 1s}` repeats all hidden checks once and
available independent service/data/runtime oracles after successful repair and
restart.2..10samples,1..5s spacing, at most20s total spacing; grade limit must
exceed spacing. Repair modes only. See [repair stability](repair-stability.md).
