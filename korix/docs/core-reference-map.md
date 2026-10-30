# Shared core: reference mechanisms and current gaps

Korix rebuilds capabilities; it does not embed SREGym. Four workflows remain
in scope. This map is an implementation audit, not a parity or completion claim.
Reference checked at SREGym commit
`53c03e673fbddc97cd285755f9b37957f9ae6d94` (October27,2026).
The following source links track upstream main and can change.

| Mechanism in reference | Korix now | Still missing |
| --- | --- | --- |
| `sregym/service/apps/base.py`, `app_registry.py`: explicit Application metadata/deploy/workload and app factories | Explicit project+Dockerfile/image+port+health contract; no stack guessing | General app adapter catalog; PostgreSQL/MySQL migrations; real-Docker proof for new explicit data adapter |
| `conductor.py` deploy and baseline; problem `baseline_duration_s`; mitigation baseline capture | App readiness and all declared hidden checks must pass before mutation; independent baseline verdict | Steady-state generated traffic, telemetry baseline, structural/resource invariants and app-specific workload protocols |
| Problem.inject_fault and `mark_fault_injected`; problem-specific recovery | Docker mutation confirmed independently using inspect/stopped state; typed authored incident compiles binding to fault | Wider fault engines, app-specific adapters, K8s/host faults; no automatic postmortem execution |
| Problem `propagation_duration_s`; conductor propagation wait | Polling expected hidden check failure under manifest deadline; fault verdict captured before agent | Telemetry convergence semantics and sustained/controlled workload faults |
| DiagnosisOracle / LLMAsAJudgeOracle and mitigation oracle are distinct | Native agent submits to independent functional checks | Independent root-cause/diagnosis scoring; stage-specific submission contract. A repair pass does not prove correct diagnosis |
| MitigationOracle captures original resource/replica expectations; custom oracles test problem semantics | Hidden functional checks, optional command assertions and sustained pass window, all checked before and after fault | Domain-specific data/invariant/resource-preservation checks, formal forbidden-fix policies; only configured checks can detect a shortcut |
| Stratus tools: read-only/mutating K8s, rollback, Prometheus/Jaeger, wait, submit | Native get_env/set_env/submit, now app-only bounded http_get; controller schemas and restricted transport | Scoped source/config edit/rebuild/restart, logs/metrics/traces adapters and reversible action journal. No arbitrary host shell/socket exposure |
| Conductor recovery and cluster-baseline reconciliation | Bounded teardown with cleanup failure unscored; config Reset recreates container | Broader snapshots and app-specific data oracles; complete recover-with-oracle validation and equivalent pinned trials |
| RunArtifacts + repeated attempts/resume/report | Result, phase ledger, redacted audit, recipe manifest, baseline/fault/repair verdicts | Source/image/agent fingerprints, complete token/cost summary, experiment resumption and repeated comparison statistics |

Sources actually inspected:
- https://github.com/SREGym/SREGym
- https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/service/apps/base.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/service/apps/app_registry.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/problems/base.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/conductor.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/oracles/env_variable_shadowing_mitigation.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/tests/integration/validate_problem.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/clients/stratus/stratus_utils/str_to_tool.py
- https://raw.githubusercontent.com/SREGym/SREGym/main/clients/stratus/stratus_agent/base_agent.py

Other authoritative mechanics checked:
- https://pkg.go.dev/net/http - controller HTTP requests, redirect policy,
  request context; Korix refuses agent-selected origins and redirects.
- https://docs.langchain.com/oss/python/langgraph/workflows-agents - graph and
  tool-loop composition; controller remains the authority for allowed tools.

Research establishes design support, not runtime verification. The default
suite uses fake Docker. The actual Python graph integration uses a scripted
provider and fake app backend. The opt-in `dockerlive` test must pass on real
Docker before that new path can be called verified. Even then the provider is
scripted, not a model-quality evaluation. Hosted hostile-build isolation is a
separate unsolved requirement. No production cluster/application is a test target.

## Shared stage-boundary preservation contract

The shared contract adds `preserve: [check-id]` to name hidden HTTP
invariants that must not be the expected fault symptom. They are projections
of the same phase verdict, not competing later probes: healthy baseline checks
all declared invariants, fault manifestation must leave preserved checks valid,
and independent grading must restore the intended behavior while preserving
the rest. A fault that breaks the supposedly preserved behavior invalidates
that scenario before the agent is scored. A repair that leaves such behavior
broken fails the app verdict.

This is stage-boundary evidence, not proof that behavior never failed during
repair. Continuous traffic and allowed disruption windows need their own
workload contract; polling while an allowed app recreation is in flight can
misattribute transient downtime. Do not label periodic probes a load generator,
or hidden HTTP checks proof of generic source-code correctness.

## Bounded stage workload

[Workload contract](workload.md) selects1..4 existing hidden HTTP checks and2..10 sequential
samples with1..5s spacing (at most20s spacing total). It runs after baseline
correctness and after final repair checks, inside those phase deadlines. Every
sample must pass. Baseline workload failure is unscored environment/setup;
post-repair failure is an app failure. Results retain bounded sample verdicts,
counts, failures and elapsed time. The client refuses redirects and caller
origins and refreshes the run app address every sample. Requests have2s bounds.
No workload is concurrent with fault injection or agent mutations: allowed
recreation downtime therefore cannot be called a preservation violation by
this measurement. No continuous availability, stress/throughput, distributed
telemetry or SREGym workload parity claim follows. GET endpoints must be safe
and synthetic. Failed requests remain evidence, not a load-generator crash.


## Explicit SQLite seed/reset slice

The shared admission/runtime now prepares bounded declarative fixtures, binds
one writable run-owned volume, checks labels/attachments, seeds before app
startup, and durably records read-only content readback. See [data/reset](data-reset.md).
This is one adapter, not full first-mode or SREGym coverage. The consulted local
reference above predates separately counted upstream e382324e8a2ee6671a40dbcc06da95cc3c907c66;
no claim about changes between those revisions is made here.

Additional owning code inspected at the stated reference: `service/apps/gitea/recovery.py`
(stable business snapshot independent of volatile identities), `service/apps/persistent.py`
(scoped storage cleanup and wait), and `conductor/oracles/apps/saleor/database.py`
(application-level checkout beyond database liveness). Korix uses a separate
read-only seed-time cell check and existing hidden HTTP preservation; it does
not yet reproduce their PostgreSQL recovery workflows or Kubernetes lifecycle.


## Mode1 crash/restart slice and reference drift

Fetched upstream e382324e8a2ee6671a40dbcc06da95cc3c907c66 and compared it with
53c03e: the four owning data/lifecycle files above are unchanged. The conductor
adds an explicit pod-networking check before metrics setup. Korix still lacks
that Kubernetes environment and does not claim an equivalent probe.

Additional owning code inspected: `conductor/problems/kubelet_crash.py`,
`conductor/oracles/kubelet_crash_mitigation.py`, and Stratus
`tools/kubectl_tools.py`. Upstream distinguishes root cause from dependent
service symptoms and grades live workloads/data/topology independently of
restarting node daemons. Korix's new process-crash recipe explicitly does NOT
model kubelet/node loss: it confirms one primary container stopped and permits
scoped restart, then uses hidden serving/data checks. Config-induced stopped
apps now reach symptom checks rather than being called infrastructure failures.
This improves one causal family, not mode1 parity. Major gaps remain diagnosis
scoring, rich app adapters, network/resource/storage faults, source/config
repair, telemetry, transaction correctness and full pinned recovery/reset.

## Structured data-oracle slice

Consulted `conductor/oracles/apps/gitea/database_recovery.py`: its
`compare_records` compares stable business identities/content and checks
unintended duplicates while permitting fresh work. Korix now implements strict
hidden JSON equality and identity-keyed record preservation, through the SAME
phase checks, with explicit additional-work policy and bounded parsing. See
[independent data checks](independent-data-checks.md). This does not implement
its database replicas, backup archive integrity, acknowledged journal replay,
git inventory or transaction workflows. HTTP projections are limited evidence,
not a replacement for those application-specific oracles.

## Dependency investigation/repair slice

Owning `cart_service_failure.py` and `payment_service_unreachable.py` inspected:
root cause/dependent operations and app-specific fault flags are explicit.
Korix now offers scoped graph service state/restart tools and an authored
nonprimary process-crash recipe, with independent final record checks. See
[service tools](service-tools.md). This is NOT those flags, app workflows,
Stratus Kubernetes breadth, transaction correctness or full incident coverage.

## Private trajectory boundary

Consulted `sregym/run_artifacts.py` and Stratus driver's trajectory serializer:
controller-owned artifacts remain outside agent writes, tool-call identities
must survive serialization, publication happens after runtime cleanup. Korix now
fsyncs private tool request/response pairs with sequence/time and reopens local
run evidence explicitly. See [private run history](private-run-history.md).
This is not full ATIF, opaque publication, browser-safe raw history, tamper-proof
storage, complete model reasoning or automatic abandoned-runtime recovery.


Private history retention follow-up: controller-only credentials remain outside
the tool trace schema. Persisted copies withhold recognized environment tool
values and filter common credential fields/shapes; native correlation survives.
This is not universal secret detection or a safe-to-share export. App/model free
text can retain unknown or encoded private data; no secret stores are read.


## Scoped service-log investigation

Stratus `clients/stratus/tools/kubectl_tools.py` explicitly includes `kubectl logs`
in read-only tools and distinguishes interactive follow. Korix adds its own
fixed no-follow100-line/8192-byte service log tool through the same scoped
native gateway/Python graph. It is not general kubectl, metrics, distributed
traces, shell, full log retention or diagnosis scoring. Logs can contain private
app text despite best-effort common credential filtering; they are untrusted
observations, not instructions. Real-Docker log tool verification remains open.

## Actual runtime image boundary

SREGym `service/container_runner.py` pins its default agent image by source tag
and digest. Korix now observes actual app/service/observer local Docker IDs,
uses the app ID for same-run config/reset recreations and the selected built
agent ID for startup. Private `runtime-images.json` preserves these facts.
See [runtime identities](runtime-identities.md). Registry/source/dependency
pinning, deterministic builds, cross-run helper pinning and cross-run reproduction
remain incomplete; this is not a stronger declaration-fingerprint claim.

## Independent runtime topology preservation

Inspected HPA mitigation's `_evaluate_once` requirement that an HPA must still
target the healthy Deployment, and rolling-update oracle strategy/availability
checks. Korix now compares selected controller-owned actual Docker projection
at setup/baseline/grade for every app service. Changed runtime topology cannot
pass merely on healthy HTTP, unreadable state is unscored, environment repair
is not frozen. See [runtime invariants](runtime-invariants.md). This is not
all forbidden fixes, continuous/host/network-policy integrity or diagnosis.


## Scoped dependent-service config repair

Inspected `payment_service_unreachable.py`: failing dependent operations stem
from app-specific configuration, not necessarily a dead process. Korix adds its
own explicitly service/key-scoped env repair through gateway/native/Python,
using current confirmed recreation and retained image/run volume. This is not
that feature flag/ConfigMap or checkout/payment workflow. File/source repair,
full telemetry, broad adapters and transaction correctness remain open.

## Direct seeded database preservation

Gitea `database_recovery.py` grades database records independently of app health,
then archive/git/journal state. Korix adds a separate controller read-only SQLite
fixture oracle before injection and after repair so correct-looking HTTP cannot
mask changed backing records. See [direct data oracle](direct-data-oracle.md).
Exact seeded tables only: no new-work policy, journal, PostgreSQL/MySQL,
replicas/archive/git or general transaction correctness. Unavailable storage is
unscored; new real-Docker oracle execution remains unverified.
