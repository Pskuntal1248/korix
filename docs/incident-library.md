# Incident-library execution

Status: implemented locally and tested with fake provider/backend. This is not
proof of real Docker, live model repair, general application import or full
SREGym parity. Korix owns this implementation; it does not embed SREGym.

`korix incidents` lists authored, versioned recipes, their source and limits.
Mode1 compiles a selected recipe and explicit app binding to the same lifecycle
used by custom faults. A report is evidence for authoring a recipe, never code
or instructions to execute. There is no upload-a-report-to-arbitrary-app magic.

## First authored pattern

`config-propagation-invalid`, version `1`, is inspired by the configuration
propagation failure in [Cloudflare's November18,2025 postmortem](https://blog.cloudflare.com/18-november-2025-outage/).
The report describes a database-permissions change producing duplicate feature
entries, a larger feature file, global propagation, a proxy size limit and
service failures; recovery replaced the file with a known-good version.

Korix models only this causal abstraction: configuration delivered to a serving
app violates its own supported values, requests fail, a permitted configuration
change can restore functional behavior. Its environment-variable mutation is
NOT reproduction of ClickHouse permissions, duplicate feature-file records,
size-limit enforcement, distributed rollout, production scale or the exact
Cloudflare root cause. This is deliberately tagged as an inspired pattern, not
an exact benchmark recreation. More faithful recipes require matching app
capabilities and additional injectors/oracles.

Bind the incident in the scenario:

```yaml
mode: incident_library
incident:
  id: config-propagation-invalid
  version: '1'
  target: app
  key: YOUR_NONSECRET_SETTING
  value: INVALID_VALUE_FOR_YOUR_APP
  expectedCheck: functional-request
```

The app must consume this named non-secret environment setting. The invalid
value and expected check must be chosen for that app. Include the key in
`agent.visibleEnv` and allow `get_env`, `set_env`, `submit`, plus `llm` for the
native model agent. The model sees the separately authored symptom task and
permitted observations, not the recipe, fault parameters, source report or
hidden checks. Keep answers/root causes out of the task unless intentionally
running an assisted-repair experiment. The shipped example documents a normal
setting, so it is a narrow assisted config-repair exercise, not blind diagnosis.

## Application contract and gates

- `--project DIR` supplies the build base, not an automatic stack detector.
  Use `app.build` with a Dockerfile/context/port or a prebuilt image.
- Define app health and independent correctness checks, including regression
  and data checks where the application needs them. A root HTTP200 alone is
  usually not enough. The engine evaluates exactly what the author supplies.
- This recipe currently rejects Compose and schema/fixture imports. Those
  original product requirements remain open, not silently ignored or replaced
  with a fixture. Fresh-container repair loses writable app filesystem state.
- Every run requires a healthy baseline, independent confirmation of mutation,
  and failure of the bound expected check before the agent starts. A no-effect
  fault is unscored, not a successful repair. Baseline/manifest gates establish
  observed suitability for this run, not general compatibility certification.
- An agent calling submit does not pass the run. Hidden checks grade the actual
  app after repair. Bounded teardown runs on normal failure/cancellation too;
  host/process death can still leave labeled resources for cleanup.

Outputs include `result.json`, `ledger.jsonl`, redacted gateway audit and a
controller-only `incident-manifest.json` with recipe provenance/binding/fidelity.
Keep the entire output directory outside app AND agent build contexts. Korix
rejects an output path inside either context, resolving existing symlinks.
Build contexts themselves are operator-selected and may contain sensitive files;
inspect them and their Dockerfiles/ignore rules. This path check is not a secret
scanner or a secure hosted-build boundary.

The result records the original `incident_library` mode. App/source/image
fingerprints and pinned agent/runtime evidence still need richer artifact
capture before claiming fully reproducible version benchmarking. Diagnosis
quality is not independently graded by this path; mitigation is the configured
functional verdict. Do not label a functional pass as full root-cause accuracy.

## Development validation

```
make check
KORIX_NATIVE_PYTHON=/path/to/pinned/python go test -race ./cmd/korix -run TestNativeLangGraphCLIWithFakeProviderAndBackend -v
```

The latter launches real Python/LangGraph and a real local HTTP broker, but
uses a scripted provider and fake application backend. It proves cross-layer
wiring/independent HTTP grading/cleanup, not Docker import or model competence.
No model spend is needed. The example `test/incident-library/scenario.yaml`
retains non-resolving endpoint/model/price placeholders. Do not run paid calls
until the exact route, disclosure, budget and independent spending cap are
approved and verified. A real Docker native-path validation remains separate.

## App observation and model-free live gate

The native reference additionally exposes `http_get(path)` when the scenario
allows it. It fetches only this run's app, returns status plus a capped8KiB body,
refuses arbitrary origins and does not follow redirects. No response headers or
controller checks are returned. App bodies can contain private data or malicious
instructions. Opting into this tool exposes those observations to the agent and,
when included in history, to the configured model provider. It is not a secret
scrubber; use synthetic data, app-specific permitted paths and a deliberate
external-disclosure policy before live model use. Paths/bodies are not put in
the gateway audit. `restart_app` now starts/restarts the primary run service with current config and volumes.
Other tools (shell/files/logs/telemetry) are not built.

On a machine with Docker running, from the repository root:

```
go test -tags dockerlive -count=1 -v ./cmd/korix -run '^TestLiveNativeIncidentCLI$'
```

This builds the supplied synthetic app and pinned Python/LangGraph agent image,
uses real Docker containers and the restricted pipe, injects an incident, and
runs scripted native http_get/get_env/set_env/http_get/submit calls through a
local HTTP provider stub. It never reads `.env` or an external model key and
never calls a paid provider. Docker may download public base images and Python
packages, and the test creates/removes only its labeled test resources. It is
not offline, not a user's arbitrary app import, and not AI diagnosis evidence.
The result must show healthy baseline, expected fault, independent repair pass
and no cleanup error; failure is not a pass. In this development environment
Docker is unavailable, so this test is compile-checked but NOT run successfully.


## Versioned graph and process-crash coverage

Configuration recipe v2 accepts an explicitly admitted graph and optional
[declarative SQLite seed](data-reset.md). v1 retains its original single-app
contract. Generic imports/migrations and broad database adapters remain absent.

`service-process-crash` v1 is an authored crash archetype, not a production
postmortem reproduction. It uses confirmed process_kill on the declared primary
service and requires restart_app/submit. restart_app takes no arguments, never
selects another service, never runs a host command, and retains current config
and run volumes. It starts a stopped container or restarts a running one,
confirms running state and refreshes the check address. Graph repair waits for
readiness; hidden checks still independently decide functional recovery.
Post-fault preservation must target unaffected dependencies, not demand the
killed API remain available. A successful restart cannot prove diagnosis.

Both actual Python/LangGraph native CLI flows pass with fake backend/scripted
provider; additional opt-in real-Docker gates, NOT yet passed here:

```
go test -tags dockerlive -count=1 -v ./cmd/korix -run '^TestLiveNative(ExplicitSeed|ProcessDataPreservation)CLI$'
```

The new fixtures include a second declared record absent from app auto-seeding,
a direct hidden DB-service preservation check and two fresh graph deployments.
This is seed/content/lifecycle coverage, not PostgreSQL recovery, Kubernetes
faults, broad incident-library parity or real-model competence.

`dependency-process-crash` v1 adds an explicitly bound nonprimary graph process
crash. It requires [scoped service tools](service-tools.md), not primary-only
restart. This is an authored archetype and does not inflate the catalog with
claims of historical incident reproduction or SREGym parity.


## Dependency-operation configuration recipe

`dependency-config-invalid` v1 requires a policy-admitted graph, explicitly
nonprimary target and named non-secret env key, expected hidden operation check,
and independent allowedServices/serviceEnvKeys repair grant. It requires
service_http_get, set_service_env and submit; it never derives the key/value or
hidden check answer into the agent's task. The existing lifecycle/injector and
independent baseline/fault-preservation/final data/topology oracles are shared.

Reference: SREGym's [payment_service_unreachable.py](https://github.com/SREGym/SREGym/blob/main/sregym/conductor/problems/payment_service_unreachable.py)
configures paymentUnreachable in flagd so checkout's payment-client calls use an
unreachable destination while browsing/cart may work. Korix's recipe is inspired
by this dependent-operation/config separation. It does NOT implement that flag,
ConfigMap, gRPC client redirect, payment workflow, diagnosis judge or alert oracle.

`test/multiservice/dependency-config-scenario.yaml` demonstrates a safe synthetic
binding: API and DB /health stay up; DB record operation fails under RECORDS_MODE;
only db/RECORDS_MODE is writable. Initial admitted env, service HTTP observation,
native Python tool calling, dependent repair, direct SQLite fixture preservation
and topology checks are joined in one path. A local integration runs the actual
Python graph through broker/gateway/shared graph runner and executes only fixed
controller seed/oracle code against real temp SQLite. Docker/network/image
behavior and provider decisions are simulated. Two fresh successful local DB
attempts, no-repair failure and healthy-looking HTTP with corrupted backing data
are tested. None establishes arbitrary own-app import or model competence.

The single mode1 gate now includes this local integration and explicit scenario
admission. Its opt-in real-Docker route adds TestLiveNativeDependencyConfigRecoveryCLI
with two fresh deployments and required direct DB/pre-agent/topology evidence.
It compiles here but has NOT succeeded on real Docker here. The old synthetic
user-run evidence remains the only runtime success record; no parity claim.


Dependency run-network detachment and explicit bounded CPU reduction are also
selectable through pinned inspired incident recipes. See [resource incident
bindings and fidelity limits](resource-incidents.md). These reuse the existing
custom-fault engines; they are not Kubernetes NetworkPolicy or calibrated
SREGym CPU-throttling reproductions.
