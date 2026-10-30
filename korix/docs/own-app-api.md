# Owner-local project onboarding to reopened run history

The backend no longer requires each experiment to be manually preconfigured in
the server allowlist. An operator still chooses trusted local project roots and
resource/build policies. An authenticated browser can then discover supported
inputs, supply the app-specific choices, register an admitted incident-library
binding, start it, and reopen its history through one API.

## Operator configuration

Existing `experiments` entries remain supported. `projects` adds roots eligible
for explicit onboarding, not permission to execute all code in those roots:

```json
{
  "experiments": [],
  "projects": [
    {"id": "my-web", "name": "My web app", "project": "../my-web"},
    {"id": "my-graph", "name": "My service graph", "project": "../my-graph",
     "runtime_policy": "graph-policy.json"}
  ]
}
```

Paths resolve relative to the server config. Browser requests use project IDs,
never filesystem roots or runtime policies. History and token files must remain
outside every selected project tree, including projects with no experiments.
The existing loopback, bearer, exact Host/Origin and single-active-run controls
apply. This is not a public repository upload/build service.

## Frontend sequence

1. `GET /v1/projects`: returns operator-selected IDs and display names only.
2. `GET /v1/projects/{id}/discovery`: reads metadata without running scripts.
   Dockerfiles become unconfirmed single-build candidates; context, port and
   readiness still need confirmation. Compose candidates are checked against
   the installed subset and selected operator policy. Supported service IDs,
   ports, readiness and dependencies are returned without config values or
   host paths. Unsupported Compose is explicit, never executed or replaced
   with a bundled fixture. Discovery also returns the pinned incident catalog
   and required owner inputs. Language manifests alone do not become runnable.
3. `GET /v1/onboarding/schema` returns the structured profile input schema.
   `POST /v1/onboarding` with `project_id` and `profile` supplies that object
   directly. Field names follow the onboarding contract, such as `apiVersion`,
   `visibleEnv` and string durations like `30s`. It contains the selected
   app, pinned incident/expected symptom, agent/tool scope, real business and
   unrelated preservation checks, limits and optional data/config/restart.
   A form can send these fields without generating YAML; there is no inferred hidden answer or
   default provider/model. Unknown fields and missing/unsupported bindings
   return a rejection. The response contains the generated `experiment.id`,
   availability and missing-evidence notices, not the private profile.
4. `POST /v1/runs` with that `experiment_id` and an `Idempotency-Key`: uses the
   existing shared CLI admission/runner, not a second execution engine.
5. Read `/v1/runs/{id}`, `/result` and `/events` as before. Failed and unscored
   attempts remain in the same durable history, not only successful runs.

Registration does not deploy or start a run. API model configuration is still
rejected, even if present in an otherwise valid profile. A scripted container
agent can exercise this flow without a provider. This does not waive reviewed
CLI model, budget or independent key-level cap requirements.

## Reopening and changed inputs

Private registrations are stored atomically at mode0600 in the history root's
`.onboarding` directory. Their content-derived identity covers profile, selected
project/operator policy binding and admitted declarations. Identical requests
reuse a registration. A service restart reopens admitted registrations alongside
run history. Changed operator config/policy or admitted Compose/config/data
inputs disable a registration instead of silently repinning it. Re-onboard the
reviewed input to obtain its matching binding. The executor rechecks declarations
again before calling the shared runner. This is not a source tree/build/image
reproducibility fingerprint; source bytes can still change. There is a bounded
registration count, not an unbounded project upload store.

## Evidence and remaining scope

The joined test uses an independent temporary owned project with a Dockerfile,
actual local HTTP baseline/fault/repair, scripted scoped gateway tools, shared
CLI runner, durable registration and service/store reopen. It tests both repaired
and no-repair attempts plus safe detail/result/event reads, arbitrary path/model
rejection, supported/unsupported Compose discovery and changed declaration
refusal before and after service restart. Docker lifecycle is simulated. Existing
native Python/LangGraph joined suites remain separate coverage. No new real
Docker deployment or real model competence follows from this API test.

The actual SREGym source at commit1793a738a9a9113ae7d44f9659970cac5cb2a66f
was consulted: `sregym/service/apps/base.py` separates explicit app metadata,
expected-healthy deployment and optional workload; `sregym/conductor/conductor.py`
separates run lifecycle and per-attempt evidence. Korix uses its own explicit
compiler and shared runner, not upstream Helm/Kubernetes/deployment code.
This API workflow is Korix's product integration, not an upstream UI feature
or parity claim.

Still missing: arbitrary code-only onboarding without a prepared Dockerfile,
general Compose/Kubernetes, broad database/workload adapters, automatic business
correctness, real Docker/model validation of newer paths, full safe raw-output
export, and the separate frontend implementation. The discovery/registration
API removes preconfigured-experiment plumbing, not those remaining gaps.


## Structured profile transport

`profile` is a typed JSON object, not a JSON-encoded YAML string. The schema
covers single/Compose selection, incident, agent/grants, checks, preservation,
config/data/restart and limits. Unknown fields, duplicate fields at every JSON
object level, ambiguous simultaneous `profile`/`profile_yaml`, non-object inputs,
numeric durations and multiple documents are rejected. Input still goes through
the same typed compiler. The optional legacy `profile_yaml` transport remains
available; both canonicalize to the same private registration identity. Model
fields being described in a schema do not enable them for API execution.

When KORIX_NATIVE_PYTHON is set, the joined owned-app API test runs an actual
local Python scripted agent through the scoped gateway for get_env/set_env/submit,
not an in-process tool imitation. The same HTTP baseline/fault/repair and reopened
history assertions apply. Docker launch/isolation remains simulated and this is
not an LLM/LangGraph intelligence test. Existing separate Python/LangGraph tests
cover native model-tool messages against a simulated provider.

## Plain source without an authored app Dockerfile

The bounded [explicit source preparation route](source-preparation.md) generates
a reviewed single-app Dockerfile from owner-selected base image, exact source
files and literal install/start argv, then registers a private selected-byte
snapshot through this workflow. POST source-plan first, then confirm its digest
in onboarding. This removes Dockerfile authoring for that explicit route, not
all manual app choices, broad language inference, hostile-build isolation or
real Docker/model validation. Earlier references here to requiring an authored
Dockerfile are superseded only for this bounded source-preparation route.

## Business observations while injection and repair run

Structured profiles can now include workload fields `duringRepair: true` and
`maxDuringSamples: 2..120`, alongside existing selected HTTP check IDs, bounded
interval and baseline/final sample count. Read-only requests begin immediately
before injection and continue at the declared low rate until repair ends, a
sample cap is reached, or the run is cancelled. Each completed sample writes a
durable value-free ledger row (sequence, request/failure count and timestamp).
Observation/sink failures make the attempt unscored; expected application
failure responses while faulty are recorded, not mistaken for failed repair.
Independent final business/data/runtime/readiness grading remains in force.

The result's `during_workload` reports verified/stopped, samples/requests/failed,
and `budget_exhausted`. The API projects only those counts/booleans. Cap reached
means coverage stopped early, not uninterrupted workload for the rest of repair.
Cancelled in-flight samples are not reported complete. This is bounded low-rate
read-only business traffic, not concurrent accepted-write transactions, stress
load, a continuous availability guarantee or an SREGym workload reproduction.
The actual reference is SREGym conductor.py's start_workload before agent solving;
Korix's own implementation uses existing hidden-check transport and phase ledger.

Tests use actual HTTP with a deliberately slow repair: healthy before injection,
failing during repair, healthy after it. They verify outage samples do not fail
an independently successful repair, samples persist, stop is idempotent, sample
cap is explicit, observer/sink failure prevents verification and pre-agent sink
failure prevents injection/agent work. Source-plan/structured-onboarding/native
Python API tests include this workload through the shared runner.

Profiles can also select `data.acknowledged.timing: during-repair` with optional
`interval_ms: 100..5000` for the existing explicit synthetic SQLite-row fixture.
This starts bounded receipt-grounded HTTP writes after fault preservation and
concurrently with the agent, then joins and independently reconciles accepted
rows before final grading/restart. Reports use existing safe acknowledged-work
counts. It is not continuous traffic or a general write adapter. See
`acknowledged-work.md` for uncertainty, cancellation and snapshot exclusions.
