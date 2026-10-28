# Runtime topology preservation oracle

A healthy HTTP reply is not enough if recovery removes a required component or
changes the app's runtime boundary. Docker mode1 now records a controller-only
selected projection immediately after setup, independently rechecks it before
fault injection and at final grading, and includes `runtime_invariants` in the
recorded engine result. It checks every declared graph app service, not just the
primary HTTP target. No agent tool can write or choose this baseline.

The projection compares actual image ID, memory/CPU/PID limits, read-only and
privileged settings, added/dropped capabilities, security options, tmpfs,
network mode/attachments and volume mount type/name/destination/read-write.
Environment values are intentionally excluded: config fault injection and
repair must remain possible. Running state and dynamic IP/host ports are also
excluded because restart/recreation can legitimately change them; functional
checks still decide whether the app runs and serves correct data.

A changed projection prevents a pass even if independent HTTP/data checks
recover. The result is a scored app violation, not an assertion that a particular
actor caused it. An unreadable/malformed/missing projection is an environment
failure and unscored, never a fabricated violation. Baseline mismatch before
fault injection is unscored too. Teardown still runs in every case.

This is a selected topology oracle, not complete forbidden-fix detection or
proof of security. It compares setup to grade, not all intermediate moments;
it does not inspect helper topology, network rules, labels/ownership changes,
actual volume contents, runtime exec edits, host state, arbitrary extra
containers, process identity, complete Docker settings or application semantics.
It does not prove setup matched every intended security declaration. Those
checks and continuous monitoring remain open. Snapshot fields stay controller
memory only; the result holds booleans/scope/stable violation codes, not env,
host source paths or raw Docker inspect output. Private image evidence remains
separate. Backends without this optional oracle report no invariant verdict,
not implicit success.

SREGym's HPA mitigation oracle rejects deleting the required HPA even when a
Deployment becomes healthy; its rolling-update oracle also tests strategy and
availability rather than only steady-state health. Korix implements this
smaller Docker projection boundary, not Kubernetes/HPA/rollout parity.

Automated tests show healthy HTTP repair rejected on changed topology,
unreadable state unscored, config-env repair accepted, ordering normalization,
strict malformed/oversize refusal and teardown on all paths. Tests use fake
Docker and actual local HTTP; new real-Docker invariant checks are unverified.


A separate `fault-preservation` lifecycle checkpoint now runs after the intended
symptom is confirmed and before agent handoff (or no-agent observation). A fault
that already changed preserved seed data or the selected runtime projection is
invalid/unscored, not a failed repair. Unavailable evidence is also unscored and
the agent is not started. The result stores `fault_data_verification` and
`fault_runtime_invariants` separately from final-grade evidence. Optional absent
oracles remain absent, never implicit checks. This is a stage boundary, not
continuous monitoring, and does not establish who caused a change. Final-grade
changes remain app failures without attribution to an actor. Local fake-backend
tests cover changed, unavailable and partial replies, skipped agent and cleanup;
new real-Docker execution of the extra checkpoint remains unverified.

## Declared graph environment preservation

Graph mode now separately checks each explicitly declared non-secret environment
key against its authored original value at baseline/final/restart grading. Only
those named keys are selected by a fixed Docker inspect template; image-inherited
and host variables are not returned or retained. Values never enter verdicts.
Missing, changed or duplicate selected keys are violations. Malformed, unexpected
or unavailable observation is unscored, not an assumed match. This is not a full
image-environment read or secret scan.

Before agent handoff, only a controller-confirmed injected env key/value may
differ; all unrelated declared keys remain strict. Final grading has NO injected
exception, even if an alternate value happens to restore the HTTP operation.
Authors needing alternative acceptable configurations must not treat this
adapter as accepting them. This intentionally tightens the authored graph
contract, while single-app undeclared/inherited environment remains outside it.

Joined stale-snapshot replay tests now reject unrelated env drift even when
repair/data succeed, and keep unavailable env observation unscored. Existing
native config-repair success and no-repair negatives are retained. Docker inspect
behavior is simulated; the template is separately exercised with Go's template
engine and selected/duplicate/missing/private-extra fixtures. New real-Docker
proof remains open. Source basis inspected: SREGym env_variable_shadowing.py and
its mitigation oracle independently verify declared configuration alongside
functional content. This is not Kubernetes duplicate-env or rollout reproduction.

## Mutating-tool boundary guard (graph runtime)

The gateway now runs a controller-only constraint check after every scoped
set-env/config, restart, reconnect, CPU restore, SQLite restore or accepted-work
replay call, even when that call reports an error. App running state/HTTP health
and data contents are deliberately excluded from this guard: allowed repair may
restart processes or restore data. Independent data/functional grading remains
separate. The guard checks original image/resource/security/network/mount
projections, permitting the exact confirmed injected CPU reduction or network
detachment until restored. It preserves declared non-writable env/config keys
at original or exact injected state. Expressly writable keys may take candidate
values while the agent investigates; final strict original projection still
applies at grading. Primary environment is writable only if set_env is offered.

A confirmed violation latches an agent-class scored failure. An unavailable or
malformed observation latches an environment-class unscored failure. Later
restoration and submit cannot erase either result, and subsequent mutations
are refused before effects. Read-only investigation/submit remains available;
the agent sees a generic refusal, never hidden values or oracle detail. Existing
durable started/ended tool evidence retains the refused action status.

This is not continuous enforcement: changes entirely between observations,
changes outside this projection, helper/host/network-policy integrity and
arbitrary app-code behavior remain unproven. Direct backend methods are not a
public untrusted-agent API; the restricted gateway owns this boundary. Repeated
full inspect/config-helper reads add latency inside the existing call deadline.
A deadline that prevents observation is uncertainty, never an assumed pass.

Automated controller tests latch a temporary resource change even after its
later restoration, distinguish malformed observation, and block another effect
after the latch. The native own-app Python/HTTP/TCP/SQLite repair path covers
transient runtime and unrelated JSON-config drift restored before submit, plus
observation failure. Docker/provider responses are simulated. Existing network,
CPU, missing-key, full/stale snapshot restore and replay native paths pass the
guard; no new actual Docker or model-quality evidence follows.

## Independent final service liveness

Final grading now reads only `.State.Running` for every declared app service,
separately from runtime topology and functional/data checks. The private result
records `service_liveness` with verified/passed, number checked and stopped
service IDs. A healthy primary API, intact SQLite contents and unchanged
image/mount/resource projection cannot hide a stopped required dependency.
Stopped state is a scored app failure (`required_service_stopped`), not proof
that the agent caused it. Unavailable/missing/malformed/duplicate state is
unscored (`service_liveness_unverifiable`). Cleanup still runs.

The restart probe retains its original liveness result and reruns the same
all-service check after selected restarts. A dependency stopped afterward fails
restart durability. No liveness checkpoint runs during agent mutations, where
allowed restart/restore downtime is expected. This is a running-state assertion,
not readiness, replicas, endpoint correctness, rollout completion or continuous
availability. Existing business/HTTP/TCP/data checks remain necessary. All
current graph services are long-running required services; one-shot jobs are
not supported by this adapter.

Browser result/detail exposes only verified/passed/services_checked, not private
service IDs. Automated tests cover healthy primary plus stopped dependency,
unknown state, restart regression and withheld private names. The joined native
own-app Python/HTTP/TCP/SQLite path includes a healthy functional/topology result
but simulated stopped required-service state and must fail. New Docker state
inspection has no actual Docker evidence here. Owning SREGym env-shadowing
mitigation at1793a738a9a9113ae7d44f9659970cac5cb2a66f independently requires desired
replicas/current rollout/ready endpoint; Korix does not reproduce those K8s checks.

## Declared service readiness at final and restart grading

After independently checking that every declared service is running, grading
also probes each service's declared HTTP readiness path/status or fixed TCP
connection readiness. This is separate from business checks: a cached healthy
API result cannot hide a required dependency whose declared readiness fails.
A known readiness failure is scored `required_service_unready` without assigning
blame to an actor. Missing definitions, observer transport/state failure or
cancelled grading remain unscored `service_readiness_unverifiable`. If liveness
already proves a service stopped, readiness is not collected and the existing
`required_service_stopped` classification is retained.

The private result includes `service_readiness` with verified/passed, service
count and unready IDs. Restart probes retain `before_readiness` and recheck all
declared services after the selected restarts. This is a point-in-time check,
not readiness sustain, business/protocol correctness, continuous availability,
replica/rollout evaluation or Docker Healthcheck interpretation.

This is a bounded analogue of the required-deployment/collateral-health split
in SREGym's deployment_readiness.py, not a Kubernetes deployment oracle. Native
local testing removes the dependency health business check, then changes the
actual dependency HTTP readiness to 503 after repair while API/business checks,
backing SQLite rows, topology and running state all remain healthy. The run
still fails readiness. Docker lifecycle/provider decisions are simulated.
