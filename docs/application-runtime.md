# Application runtime contracts (experimental)

Korix targets SRE failure/recovery tests and developer correctness/agent repair
checks on one engine. Current functionality is narrower than the full product.

## Preparation is not execution

`korix prepare <directory>` reads nested package/build manifests and fingerprints
those metadata files. It follows no symlinks, skips common dependency trees,
reads no `.env`, installs nothing and executes no repository scripts. Evidence
kinds include Node, Python, Go, Rust, JVM, .NET, Ruby, PHP, Elixir, Dart and Docker.
That is a detector registry, not a promise to build/run these ecosystems. Script
names, not script bodies, are emitted. Scan budgets are operator flags. An
incomplete scan exits nonzero. `runnable:false` is deliberate: general automatic
code-only runnable import is NOT implemented. Metadata hashes are NOT a complete
source digest or a reproducible app-image identity.

## Versioned graph

`korix/application-v1alpha1` declares stable services, dependencies, readiness,
image/build source, resource requests and ephemeral/run-volume state. Compilation
rejects missing/cyclic dependencies, unsupported runtime capabilities and resource
requests exceeding operator per-service or total budgets. Zero policy budgets
are invalid, not unlimited. Missing service requests receive operator defaults.
The declaration fingerprint does not fingerprint source trees, runtime images,
volume contents or observed state.

The existing `korix/v1alpha1` Scenario and single-container adapter are retained.
The new application contract is separate, not a silent schema replacement. The
four modes remain the product target; benchmark execution is still unavailable.

## Restricted multi-service adapter

The experimental path accepts an explicitly supported Compose SUBSET, not all
Compose. It does not invoke `docker compose up` on project content. Unknown
fields fail rather than having their effects discarded. Accepted service fields:

- exactly one `image` OR `build: {context, dockerfile}`
- `depends_on: [service-id]` (acyclic)
- one HTTP port in `expose: [port]`
- `x-korix-readiness: /path`, or `x-korix-readiness-tcp: true` for nonprimary dependencies (one exposed port, not both)
- optional explicit nonempty string argv `command: [python, app.py]`
- optional literal-string `environment: {DB_HOST: "db", MODE: "test"}` for approved non-secret startup config
- optional `x-korix-resources: {memory_mib, cpu, pids, tmpfs_mib}`
- optional `volumes: [name:/container/path]` (or `:ro`), declared as empty
  entries under top-level `volumes`.

Unsupported: regular Compose healthchecks/string-command/entrypoint/env_file/secrets,
includes/interpolation/extensions other than the two above, profiles, anchors,
host network/privileges/devices/socket/bind mounts, external volumes/networks,
replicas, arbitrary DB readiness protocols and every unlisted Compose field.
This is NOT general existing-Compose import. Scoped native service tools and hidden HTTP checks resolve declared graph
identities; this does not add general protocol adapters or shell execution.

Run with an operator-selected JSON `--runtime-policy PATH`. Required properties:
`per_service_max`, `application_total_max`, `default_service`, each containing
positive `memory_mib`, `cpu`, `pids`, `tmpfs_mib`, plus `trusted_local_build`.
See `test/multiservice/runtime-policy.json` for a TEST profile, not large-app specs.
Imported content cannot enable build trust. Policy is an operator input separate
from project evidence. Agent builds also require that local-build trust.

Effective memory/CPU/PIDs flags are passed for each service. Run-owned volumes
persist through recreation of a service, and cleanup removes only resources
carrying the run label, including volumes. An internal network has per-service
DNS aliases; controller HTTP uses loopback random port publications. This is not
strong isolation between app services. Setup starts dependencies and verifies
their declared readiness before dependents. Failure triggers scoped cleanup.
Application-plan.json is private and records preflight declarations/input digest.
Compose bytes are checked again against preflight before runtime side effects.

Not implemented: Docker VM/host capacity measurement, concurrent-run admission,
log/disk/image-cache/volume/build resource enforcement, arbitrary data migrations
and restoration, full-source/image/dataset fingerprints, recovery after process
or host death, generic run/cancel/watch server, multi-service model quality tests.
A resource declaration is not proof the host has spare capacity.

## Build trust boundary

A local operator may explicitly trust their own source/build context. Dockerfile
RUN steps execute code and can use the builder's network. Docker daemon access
and image/build cache are trusted. Build contexts must stay within the selected
project, and controller evidence output stays outside build contexts. Do not
place credentials or private files in source contexts expecting Korix to scrub
them. This implementation is NOT a hostile uploaded-repository sandbox and must
not be exposed as public build infrastructure. No host settings are changed.

## Synthetic acceptance fixture

`test/multiservice` is an authored test app: API plus Python HTTP-fronted SQLite
DB, seed-v1 record in a run-owned volume. It is NOT a Postgres/MySQL integration
or arbitrary user app. Tests use the normal incident runner and native Python
agent with a local scripted provider, assert broken behavior and preserved data,
repair the API configuration, check data and clean up, then repeat with a NEW
run/volume. No real model intelligence or paid provider is exercised.

`TestLiveNativeMultiServiceCLI` requires real Docker and is excluded from normal
checks. Until that gate actually passes on a target host, multi-service runtime
is code-tested only. Its prepared presence is not evidence of a live pass.

## Source basis

- https://docs.docker.com/compose/intro/compose-application-model/
- https://docs.docker.com/reference/compose-file/services/
- https://docs.docker.com/engine/containers/resource_constraints/
- https://docs.docker.com/build/building/secrets/
- https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/service/apps/app_registry.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/service/apps/base.py
- https://docs.npmjs.com/cli/v11/configuring-npm/package-json/
- https://packaging.python.org/en/latest/specifications/pyproject-toml/
- https://go.dev/doc/modules/gomod-ref

Incident recipe `config-propagation-invalid` version 1 keeps its original
single-container restrictions. Version 2 explicitly permits the primary service
of a policy-prepared graph. Same source/fidelity caveat, not a new real incident.
Primary-service tool/check scope is still mandatory; arbitrary graph targets
are not silently enabled.

### Internal-network observation correction

Some daemons accept a host publication on an internal-only network but omit the
actual mapping. Korix now keeps app/DB containers internal-only, with NO direct
host publication. Controller-owned fixed-target TCP relays join a separate
control network plus the internal app network and publish only to127.0.0.1 on
random ports. There is one relay per declared endpoint. Each is nonroot,
read-only, drops capabilities and has64MiB/0.25CPU/32PIDs limits. These observer
limits are additional to the current APPLICATION resource total and must be
included in host sizing. A unified observer/concurrency budget remains missing.
The helper is trusted fixed code with a fixed service+port target, not CONNECT,
SOCKS or arbitrary-origin forwarding. It has control-network egress; app/DB do
not join that network. All relay/network resources carry the run label and are
cleaned/checked with the same teardown. Docker build-network access is unchanged.
This correction is regression-tested against the observed missing-mapping mode,
not real-Docker verified until the native multi-service gate passes.

Sources: https://docs.docker.com/engine/network/port-publishing/
https://docs.docker.com/compose/how-tos/networking/
https://github.com/moby/moby/discussions/53256 (matching reported daemon behavior,
not proof of the target daemon version).

### Recreation and verifier timing

The graph adapter waits for the target's declared HTTP readiness after confirmed
configuration recreation and after an agent set_env repair. Docker `Running`
alone does not mean the listener is ready. This barrier precedes hidden
preservation/repair checks and uses bounded caller/readiness deadlines. It is not
a retry of the hidden oracle to hide a regression. Apps for this config-fault
path need a liveness/readiness endpoint that remains meaningful under the chosen
fault; a fault that prevents declared readiness is unscored as an incompatible
scenario/environment, not a successful repair. General disruption-window policy
and continuous availability grading remain unimplemented.

## Explicit hidden check targets

Hidden HTTP/command checks may set `target: service-id` for a compiled graph
service; omitted target remains primary. This resolves to that run's controlled
service backend/relay, never a browser-supplied URL. Unknown targets fail before
Docker setup; runtime resolution also fails closed. Fault targets now accept
explicit graph IDs but must exist and use supported config-env injection.
Checks against a DB service can verify preserved behavior independently from an
API that proxies it. This adapter still needs HTTP-fronted readiness per service;
this is NOT a generic SQL/protocol adapter. No generic data migration/reset added.
Default hidden-check HTTP client refuses redirects, preventing a graph service
from redirecting its evaluator onto an unrelated host. Agent-target tools remain
primary-only until their own explicit capability/allowlist contract is implemented.


## Explicit initial environment, not secret management

The supported `environment` form is a mapping of literal string keys/values.
No list/host-lookup form, implicit bool/number/null, env-file, interpolation or
host environment inheritance. At most64 fields,4096bytes per value,32KiB total.
Reserved Korix fields and credential-looking names are rejected; values with
CR/LF/NUL, dollar interpolation or credential-URL `@` shapes are
refused. These conservative shape checks do NOT detect arbitrary unlabeled,
encoded or innocently named secrets. Use only approved non-secret test config.
No secret store is read and no authorization to disclose private data follows.

The compiled plan copies config into controller memory, passes it explicitly to
the selected service startup and retains other current values through scoped
fault/repair recreation. Controller reset restores admitted initial config.
Public declaration JSON contains sorted environment key names, not values;
values contribute to the declaration fingerprint, so a config change changes
identity. A fingerprint is not encryption or a safe-sharing guarantee. Source
Compose files and execution arguments still hold values. Agent `get_env` remains
restricted to explicitly visible primary keys; allowedServices does not imply
environment read. Service key writes retain their independent grant.

Local tests cover string-only form, bounds/refusal before daemon effects,
compiled copy isolation, value-bound fingerprints without value output, actual
backend startup arguments, fault/repair/reset preservation and graph service
propagation. They use fake Docker/local HTTP, not new real-Docker proof or
full existing-Compose/app import support.


## Native-port dependency readiness

Nonprimary services may declare `x-korix-readiness-tcp: true` with one `expose`
port and no HTTP readiness path. The primary API remains HTTP. This removes
mandatory HTTP health wrappers from native-port dependencies. It does not add
Redis/Postgres/MySQL authentication, queries, transactions, migrations or data
adapters. Use actual primary operation/data checks, not a TCP connect, to grade
functional repair. HTTP hidden checks cannot target a TCP-only dependency, and
service_http_get explicitly refuses it instead of sending HTTP to another protocol.

The fixed controller probe runs inside this run's selected observer relay and
connects only to the compiled service DNS/port on the internal app network. A
connect to the relay listener itself would falsely pass when upstream is dead;
it is deliberately NOT the graph readiness test. No caller host, port, command,
script or credentials can be supplied. A completed connect-refusal/timeout is
readiness failure; unknown Docker/observer execution is infrastructure failure.
Probe output has no data and is not sent to the tested agent. Process restart
still waits for readiness; config injection preserves its distinct settling policy.

Source guide: SREGym DeathStarBench application.py supplies tcpSocket readiness
probes on service container ports. Korix uses this smaller Docker mechanism,
not its Kubernetes/Mongo/replica or workload implementation. Local tests join
an actual TCP-returned value with a dependent HTTP API, confirmed process-crash
and scoped restart through the shared runner; unrelated API health is preserved.
Parser, selected observer exec, actual TCP listener/closed-port, cancellation,
unknown observer and HTTP-only primary refusal are covered. Fake Docker remains
in that joined test. No new real-Docker native-protocol evidence is claimed.


## Joined native-port own-app path

`test/multiservice/native-port-scenario.yaml` is a second explicitly authored
synthetic application path: an HTTP API uses configured DB_HOST/DB_PORT to query
a separate SQLite-backed line-JSON TCP service. The dependency has no HTTP
health wrapper. It handles only a bounded read-only records operation; this is
NOT a Redis/Postgres/MySQL or arbitrary SQL adapter. Declarative seed setup and
the independent read-only volume oracle remain controller-owned.

The custom fault changes only the dependency's approved RECORDS_MODE config.
TCP readiness and API /health remain successful while /records fails. A native
Python graph uses service_status, scoped set_service_env and API operation
checks. An unchanged or wrong repair cannot pass on TCP/liveness alone. The
incident-library dependency-config recipe retains its HTTP-tool requirements;
this path uses the ordinary explicit custom-fault contract, not a silent recipe
version change. Both share the same runner and verification stages.

Local regression executes these actual Python API/TCP-service processes, actual
SQLite seed/direct-oracle code and the native Python agent with a scripted local
provider. Only the Docker/network/image/volume selection is simulated. Fresh
success repeats, no repair, still-broken repair, changed original, allowed new
identity and missing original are checked. Hidden exact HTTP checks are
explicitly narrowed to a projection in the last two policy tests; the direct
DB oracle independently catches the missing original. Processes bind loopback
and are stopped after testing. This is stronger application integration, NOT
new real-Docker, public deployment or live-model evidence.

The optional Docker gate includes TestLiveNativePortSQLiteRecoveryCLI, requiring
two fresh deployments, native tool cycles, pre-agent and final direct data
verdicts, topology evidence, image identities and cleanup. It has compiled here
but remains unexecuted here. No generic own-app auto-import claim follows.


## Explicit startup argv

Owned images/builds may need startup arguments rather than their default CMD.
The supported command form is a nonempty list of literal strings (1..32 args,
4096bytes each,16KiB total), not a shell string. Empty/null/mixed-type lists,
interpolation and control characters fail before runtime effects. The controller
never splits/expands args and does not inherit the host environment. An argv
that explicitly names an interpreter still executes app code, so this does NOT
make an imported application safe or change the operator build/code trust rule.
Never put secrets in argv; compiled plans retain it as ordinary configuration.

Compilation copies/fingerprints argv. Service startup, config-fault recreation,
repair and controller reset retain it with the pinned selected image/current
config/volumes. Restart uses the existing container config. Agent commands are
unchanged. The composite tenant app fixture now declares [python,app.py]; local
joined lifecycle asserts the selected startup args during both baseline and
config-repair recreation, and actual fixture processes execute that program.
Parser/copy/fingerprint and backend current/reset tests cover negative forms and
argument preservation. Docker remains simulated here, not new runtime proof.
This does not add entrypoint override, profiles, shell expansion, generic
existing-Compose support or source/file editing and rebuild repair.


## Explicit bootstrap capacity observation

The default live probe never infers Docker VM free disk from the host filesystem.
`bootstrap` now accepts an optional combined observation path:
`--capacity-probe-image-id sha256:... --confirm-capacity-readonly-helper
--exclusive-experiment --accept-build-resource-limits`.
The image must already be local, operator-trusted and df-capable. No image is
pulled. The confirmation permits a new bounded, networkless, read-only helper
with Docker's data-root path mounted read-only at `/probe`, solely to execute
`df -Pk /probe`. Even read-only access exposes the daemon root to that image;
do not use an untrusted image. No credentials, names or file contents are
recorded. Numeric space, image identity, daemon fingerprint and cleanup evidence
are retained in the private measurement report. The helper is removed and its
absence checked even on failure. Afterwards admission usage/identity is probed
again. A changed daemon, stale/missing data or uncertain cleanup refuses.

This does not reserve or quota disk, prove host exclusivity or cap image builds,
pulls and daemon overhead. The exclusive declaration is operator policy, not an
automatic observation. The build-risk flag acknowledges those uncapped phases;
only app runtime memory has the stated hard cap. It produces a measurement
candidate, not a scored run. No helper runs by default and routine Docker test
permission does not imply this new daemon-root exposure. The older explicit
`capacity-probe` plus fresh `--capacity-evidence` route remains available; it
cannot be mixed with the inline option. Desktop bind restrictions may refuse
the observation, in which case capacity stays unknown.

The published live baseline fixture does not supply this evidence/policy and
therefore correctly refuses on unknown capacity. It must not be labeled a
healthy-app failure or patched to assume fit. Successful positive live baseline
acceptance remains open until the explicit observation and policy are approved
and tested on the target daemon.

### Explicit positive Docker live baseline

The `dockerlive` test tag alone does not approve a daemon-root disk probe,
exclusive use of Docker, or uncapped build/cache growth. The positive baseline
requires `KORIX_LIVE_EXCLUSIVE_EXPERIMENT=1` and
`KORIX_LIVE_ACCEPT_BUILD_RESOURCE_LIMITS=1`, plus exactly one evidence route:

- `KORIX_LIVE_CAPACITY_EVIDENCE`: a fresh disk observation file bound to this
  Docker daemon. Bootstrap validates its contents and freshness.
- `KORIX_LIVE_CAPACITY_PROBE_IMAGE_ID`: an immutable, already-local `sha256:...`
  image, together with `KORIX_LIVE_CONFIRM_CAPACITY_READONLY_HELPER=1`.
  This explicitly allows the bounded no-network, no-pull, read-only helper to
  mount the daemon-reported Docker root at `/probe` and run `df -Pk /probe`.
  Cleanup and helper absence must be confirmed before admission proceeds.

Do not set these variables merely to make a failing test green. Obtain the
operator's approval for this exact exposure and the exclusive/build policies.
Missing or mixed evidence fails the positive test without starting a helper
or baseline. This is not a skip or a relaxation of unknown-capacity refusal.
