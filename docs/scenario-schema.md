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

`params.mode` is required, with no default, because the two modes test different things:

| mode | signal | meaning |
| --- | --- | --- |
| `crash` | SIGKILL | A hard crash. The Docker backend sends it from the host with `docker kill`, so it works for any image and needs no shell inside it. |
| `graceful` | SIGTERM | A shutdown request. A container's PID 1 only receives signals it has a handler for (`pid_namespaces(7)`), so an app that ignores SIGTERM stays up. The backend then reports the fault as NOT applied, with evidence, and the run ends as an unscored `injection_not_applied` environment failure. |

(This changed after a real-Docker run showed that `docker exec <c> kill 1`, the
first recipe, is silently ignored by a PID 1 without a TERM handler.)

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
