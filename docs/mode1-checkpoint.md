# Mode1 checkpoint, not parity

Mode1 and its shared engine are the priority. Benchmarking and the other modes
are later consumers of this same core, not parallel completion targets. Agents
are Python/LangGraph; the orchestrator is Go. A catalog count or code size is
not evidence of SREGym-equivalent capability.

## One check entry point

When a laptop/runtime is available, use a Python environment with the pinned
`test/agent-llm/agent/requirements.txt` already installed. This is retained for
later, not a request to run it now.

```
KORIX_NATIVE_POSTGRES=/absolute/path/to/postgres16/bin KORIX_NATIVE_PYTHON=/absolute/path/to/python bash scripts/mode1-check.sh --local
# Optional real runtime validation, requires a working Docker daemon:
KORIX_NATIVE_POSTGRES=/absolute/path/to/postgres16/bin KORIX_NATIVE_PYTHON=/absolute/path/to/python bash scripts/mode1-check.sh --docker
```

The local route requires explicit PostgreSQL16 binaries and pinned Python, and now
also runs all PG data/helper/env/source/ACK/lock graph and API lifecycle tests.
It refuses missing prerequisites instead of silently skipping these suites.
The local route runs formatting/vet/race/build, eleven actual Python graph unit tests,
both actual native-Python CLI/fake-provider/backend flows, joined dependency-config and actual native-port API/SQLite/native-agent success and negative cases, Docker-gate compile
and seed/process/dependency admission. It never silently skips missing Python.
Docker route additionally builds synthetic fixtures and runs seventeen native CLI
gates, including fresh two-repeat graph/seed/process/dependency deployments.
No `.env` or external model key is read. Docker may download public images and
Python packages. It touches only generated labeled test resources, although
image cache/build disk is used. CLI evidence stays in logged korix-results paths.
Do not delete unrelated containers or weaken isolation to make a test pass.

## Coverage and missing evidence

| Capability | Implemented and automated | Remaining |
| --- | --- | --- |
| Whole lifecycle | Shared admission/setup/baseline/confirmed fault/symptom/agent/hidden grade/cleanup; controller phase-boundary cancellation/deadline enforcement | New data/dependency/history/topology paths lack real Docker success here; full host-death/concurrent-daemon recovery incomplete |
| Apps | Explicit image/Dockerfile and controlled graph subset with bounded explicit non-secret initial env, HTTP primary/TCP dependency readiness, resource policies | General own-app import; wider protocol/business/data adapters and app catalog; Kubernetes runtime |
| Data | Declarative SQLite fresh volume/hash/cell readback, strict JSON/identity-record checks, independent read-only seeded DB schema/integrity/exact/preserved-original/composite-identity record oracle | MySQL, general backup/journal replay/replicas, concurrent/general transaction workloads; bounded synthetic pre-fault or opt-in fault-time rows independently checked, not general transactions; WAL limitations |
| Incidents | Versioned inspired config pattern; authored primary/dependency crash archetypes, dependent-operation config and declared dependency network isolation/CPU quota reduction | Broad source-grounded catalog; directional network policies/memory/disk/storage failures; broader source/app-specific faults |
| Investigation/repair | Native Python get/set env, HTTP, primary restart, scoped graph status/restart/logs/dependent HTTP and service/key-scoped config repair; bounded private single-build source repair and numeric service resource samples | Arbitrary source/file edits, general source rebuild, distributed metrics/traces, wider config/adapters, reversible action journal; explicit single-build private source edits/rebuild and fixed graph service resource observations now supported |
| Verification | Hidden functional/data checks, expected symptom, preservation/workloads; selected runtime image/resource/isolation/network/mount invariant oracle; pre-agent fault preservation checkpoint avoids misattributing already-broken data/topology to repair | Semantic/evidence-based diagnosis scoring; exact authored-label verdict implemented separately from repair; opt-in restart/regrade and accepted synthetic row preservation, not general transaction durability; complete/continuous forbidden-fix rules, host/helper/network-policy integrity, real transaction evidence |
| Reproducibility/history | Durable results/phase/actions/usage/cleanup, private filtered boundary trajectory/inspect-run; actual app/agent/observer/seed/oracle image IDs, same-run app config/reset image pinning | Cross-run source/build/dependency/registry pinning, full trajectory/discovery/safe export, full host-death/concurrent-daemon crash recovery; filtering not universal secret stripping |

SREGym source guide: [reference mechanisms and gaps](core-reference-map.md).
Inspected 53c03e and fetched newer e382324; consulted data-owning files are
unchanged, conductor adds pod networking. Our container crash is not a kubelet
failure; HTTP record projections are not its recovery/transaction oracles.
Do not report complete mode1 or upstream parity from these narrower tests.


## What the local gate does not prove

The fresh-source local gate was rerun after each coherent core slice. Unit/fake
Docker checks exercise controller paths; actual local Python graph/SQLite/HTTP
checks exercise those components. Neither substitutes for actual Docker
volume/network/log/inspect/helper behavior or external model competence. The
Docker-native gate now REQUIRES topology verdicts, actual image evidence and
seeded direct-oracle verdicts, including fresh repeats, instead of accepting
only a top-level pass. It has compiled here but has NOT run successfully here.

Only an earlier user-run synthetic multiservice/native-scripted-provider case
has a real-Docker success record. New paths retain missing runtime evidence;
do not describe all mode1 paths as runtime-verified. No paid model/infra was
used for these changes. No laptop check is requested during the college/status
checkpoint. Continue work after status; completion is a separate evidence bar.

Declared flat JSON file config repair now joins the own-app native TCP/data
path with a separate config volume, explicit native key tool and restart
probe. Local actual-process checks use fake Docker/scripted model replies;
this adds no new real-Docker or model-quality evidence.

Explicit acknowledged synthetic work now creates bounded rows through the app,
fsyncs intent/receipt digests, and independently checks accepted backing rows
before/after fault, repair and restart. Local actual HTTP/TCP/SQLite/Python
coverage includes false-ack and lost-write negatives; Docker/model replies
remain simulated, with no new actual-runtime evidence.

The explicit JSON config/acknowledged-work/restart path is now also reachable
through pinned authored incident-library binding, with the same admission,
injection and independent oracles. It remains a synthetic mechanism, not
ConfigMap key-deletion reproduction or additional runtime/model proof.

Optional exact authored-label diagnosis is now independent of repair. A repaired
operation with wrong/missing diagnosis keeps passing repair evidence but fails
the combined score. This is not an LLM judge or general diagnostic competence.

Declared JSON missing-key drift now has confirmed deletion/absence, scoped
key restoration and a strict final config projection, joined to accepted
synthetic writes, diagnosis and restart. It is not arbitrary file deletion
or a Kubernetes ConfigMap runtime reproduction.

Focused contracts: [diagnosis](diagnosis.md), [acknowledged work](acknowledged-work.md), [JSON file config](json-file-config.md), [service tools](service-tools.md), [network isolation](network-isolation.md), [restart probe](restart-probe.md), [CPU quota](cpu-quota.md),
[direct data oracle](direct-data-oracle.md),
[runtime invariants](runtime-invariants.md),
[runtime identities](runtime-identities.md),
[private run history](private-run-history.md).

Browser history exposes bounded independent verdict summaries for diagnosis,
repair, direct data, accepted writes, selected runtime invariants and restart.
Private labels/records/config values remain withheld. Early grading failures
now explicitly report repair_passed=false, not an absent repair result. This
projection does not finish raw evidence export or host-death recovery.

Supported own-app input compilation now has `korix onboard`: explicit Compose
primary+readiness, owner-selected checks/preservation, pinned incident and agent
compile to the same admitted Scenario. It does not infer business/data truth,
execute deployments, replace unsupported apps with fixtures or close general
automatic import. See [own-app onboarding](own-app-onboarding.md).

Bounded SQLite recovery now snapshots current original/accepted work to a separate
read-only-app archive volume, injects one declared table loss, independently
preserves unrelated declared tables before handoff, and exposes scoped native
restore with strict final data plus restart checks. This is full-current snapshot
recovery, not post-backup journal replay or broader DB recovery. See
[SQLite recovery](sqlite-recovery.md). New helper/Docker behavior remains simulated
in joined local tests; no new actual runtime/model proof.

Opt-in stale-snapshot recovery now separately replays the verified accepted
synthetic tail through the app, with immutable original receipt binding and
separate durable replay intents/receipts. Restore alone fails; uncertain/partial
replay is refused without retry and unscored. This is bounded SQLite/HTTP work,
not general production journal/replica correctness. See
[acknowledged replay](acknowledged-replay.md). Docker/model proof remains unchanged.

Explicit abandoned-run reconciliation now records runtime ownership and holds a
local output lock before effects. `recover-run` previews a doubly label-scoped,
independently inspected inventory and requires its exact current digest before
removing runtime resources. Data volumes remain by default; deletion needs its
own plan/flag. Durable intents/receipts and final absence checks are reopened by
inspect-run without resuming or changing original grades/history. An actual
killed-controller test uses simulated Docker; no new daemon/model proof. See
[abandoned runtime recovery](abandoned-run-recovery.md). Global daemon concurrency,
automatic resumption and complete host-death recovery remain open.


The own-app compiler now also admits an explicit single owned image or local
Dockerfile plus port/readiness, not only the Compose route. It preserves owner
checks and pinned incident/agent inputs, rejects mixed/graph-only requirements
and never invents build/start/business truth. Both native single-app CLI repair
flows now consume its generated configuration and verify preservation/history.
Docker/provider remain simulated; this does not close general code-only import.

Recovery evidence audit closed a false-pass risk: scoped restore now has a
one-attempt durable intent/verified receipt boundary. Physical restore with a
missing receipt cannot be scored successful even if the agent submits; uncertain
restore blocks replay and retry. Joined full-current/stale-backup native cases
cover intent/helper/receipt failure with no new actual Docker/model evidence.

Graph runtime verification now independently preserves explicitly declared
non-secret env keys. Only the confirmed injected key is allowed to differ before
agent handoff; final/restart require original declared values. Unrelated env drift
cannot hide behind repaired HTTP/data, and unreadable evidence remains unscored.
Only selected declared keys are observed, not image/host environment. Local
native replay/config negatives cover this; no new real-Docker/model proof.

### Optional fault-time accepted work

Own-app graph onboarding can now emit `data.acknowledged.timing: after-fault`:
bounded accepted writes after the fault symptom and initial constraints, before
agent handoff, followed by independent rechecks. Original timing remains the
default. Fault-time writes reject snapshot recovery combinations. Native local
HTTP/TCP/SQLite tests start from the public onboarding compiler and cover repair,
missing accepted rows and uncertain effects. This is sequential traffic, not a
concurrent workload; Docker/provider decisions remain simulated in these tests.

Fault-time accepted-work results now retain their own post-write/pre-agent
checkpoint, including independent functional/preservation/data/runtime evidence.
Controller negatives ensure writes cannot clear the intended symptom or break
unrelated constraints and then reach an agent. A checkpoint failure is unscored,
not an agent repair failure. Native local success reopens the serialized result;
this adds no real Docker/model evidence.

Fixed controller helpers now share the first actually observed helper image ID
for the rest of each run, rather than resolving a mutable Python tag again for
each data/config/oracle/recovery/observer action. Actual later IDs are checked;
identity uncertainty is latched and unscored even if the agent ignores it and
submits a healthy app. First resolution and different runs remain unpinned.
This has local/fake-Docker evidence, not new real-Docker/model proof.

Graph agent mutations now have a controller-only runtime/non-writable-config
checkpoint. Violations and observation uncertainty latch across later repair
and submit; subsequent mutations are refused. Writable repair keys can still
try intermediate candidates. This closes selected temporary-shortcut paths at
mutation boundaries, not continuous forbidden-fix enforcement, arbitrary code
safety or full data/availability correctness. New negatives are local native
HTTP/TCP/SQLite/Python with simulated Docker/provider decisions.

Final and restart grading independently require every declared app service to
be running. Healthy cached API output and unchanged topology no longer hide a
stopped dependency. Unknown observation remains unscored; stopped state is an
app failure, not automatic agent blame. Browser summaries withhold service IDs.
This is running-state evidence only, not full readiness/rollout/availability.

## Joined own-app route and current evidence update

The public route now supports operator-allowlisted project discovery, explicit
structured JSON/YAML profiles, bounded confirmed source preparation, durable
registration, shared-runner Start and reopen/export. It does not infer general
business correctness, accept arbitrary Compose, host untrusted builds or enable
paid model execution. Explicit source files/base image/install/start choices
remain owner inputs. The local gate now includes the actual Python joined API
success/failure/source/reopen tests, not only prepared-scenario native tests.

Read-only HTTP samples can span injection/repair with an explicit sample cap;
expected outage samples are observations, separate from final grading. Existing
synthetic acknowledged SQLite rows can opt into bounded cadence writes during
repair, durable intent/receipt capture, join-before-teardown and independent
accepted-row reconciliation. These are not sustained production load, arbitrary
transactions or exactly-once recovery. Authenticated point-in-time JSON export
includes safe results/action/usage/phase coverage and preserves failed,
cancelled and interrupted outcomes; raw logs/prompts/tool outputs remain private.
Authored exact-label diagnosis now compiles through graph onboarding too.

These close specific joined-flow gaps, not the original fullmode1 requirement.
Wider app/data/protocol adapters (including PostgreSQL/MySQL), general source edit/rebuild,
distributed telemetry/traces, semantic diagnosis, broad source-grounded incident coverage,
cross-run reproducibility and complete detailed safe history remain open.
Actual new Docker deployment and independent model-quality evidence are still
missing. Real-model runs remain gated by explicit disclosure/budget authority
and verified independent key-level spending protection. No new paid work or
laptop validation is requested by this update.

## Scoped source repair and resource observations

[Single-build private source repair](source-repair.md) now joins explicit own-app
onboarding, pinned selected inputs/replacement bytes, native read/edit/rebuild,
confirmed image transition, business/preservation/runtime grading, safe bounded
API history and failed/cancelled reopen. An actual Python source app and native
LangGraph agent test now additionally restarts the repaired candidate and grades
again. A candidate that is healthy only on its first process start fails the
restart grade. Optional low-rate read-only traffic records the fault interval
before repair, joins before cleanup and remains separate from final correctness.

[Service resource observations](service-metrics.md) are fixed selected numeric
Docker samples with run/container binding, not Prometheus queries or traces.
The local single check entry point explicitly runs native source and source API
suites now. General graph source preparation, arbitrary code repair, complete source recovery,
broad telemetry, new real Docker and paid/external model proof remain missing.
The two source evidence layers are distinct: production-backend native tests use
actual Python app/agent with simulated Docker/provider, while API plumbing uses
scripted Python/local HTTP and simulated source build/backend effects.

One fixed declared build service inside a policy-admitted graph now supports source repair with independent all-service data/runtime constraints and restart. See version2 in [source repair](source-repair.md). This is not general multi-service source import or new Docker/model evidence.

The fixed graph source route now has production authenticated API registration/start/result/export/reopen evidence for passed/failed/cancelled runs, plus selected-input/replacement stale-binding rejection and reopened private source journal. Actual Python/TCP/SQLite processes; Docker/repair choices simulated, API models still disabled.

Opt-in bounded repair stability now repeats all hidden checks and available
independent service/data/runtime oracles after a passing repair and restart.
Late regression is separate from initial repair failure; partial uncertain or
cancelled evidence is unscored. Native actual-process and joined API/history
negatives include late data/runtime/readiness drift and mid-window cancellation.
Docker/model decisions remain simulated. See [repair stability](repair-stability.md).

Source-candidate interruption handling now has staged/fsynced atomic snapshot
publication and read-only strict journal/candidate reconciliation in inspect-run.
Actual killed-writer validation rejects partial candidates; pending deploys stay
uncertain, never auto-resumed or regraded. General runtime/agent resume and
whole-host power-loss recovery remain open. See [source crash recovery](source-crash-recovery.md).

Explicit selected Node.js source now has joined actual-runtime component evidence
through the same Go/Python engine: server.js plus immutable JSON module,
manifested source regression, native repair/rebuild, exact unrelated-record check
and restart. Confirmed-source production API/history passes terminal positive,
negative and cancelled paths. Docker/provider decisions remain simulated;
arbitrary Node/framework/package support and direct Node DB correctness are not
claimed. See [Node source compatibility](node-source-compatibility.md).

Confirmed source preparation now atomically publishes fully fsynced/verified digest snapshots. Actual killed copy permits same-confirmed-digest retry without adopting partial staging. Exact snapshot file closure rejects unselected build/agent inputs on registration reopen and execution. General host-death/registration transaction recovery remains open.


Existing explicit policy-admitted graphs can now use confirmed whole-project
file snapshots, separate from generated single-app source. Exact selected bytes
and relative setup/agent/fixture paths freeze together, while operator policy
stays independently bound outside the snapshot. Authenticated actual-process
Python->Node/SQLite source/API lifecycle reopens complete and failed/cancelled
history despite original-source changes; unexpected snapshot inputs and changed
policy refuse stale execution. This remains narrow admission and simulated
Docker/provider evidence, not arbitrary Compose or reproducible deployment.
See [project snapshots](project-snapshots.md).


The bounded PostgreSQL adapter now joins own-app environment/source repair,
receipted synthetic writes and run-owned table-lock incidents. The lock fault
checks unaffected rows while explicitly deferring locked-table rows; after exact
holder release it requires complete original rows and at least8s repeated data,
business and runtime observations. No ACK-write+lock combination, generic SQL,
replication or production-auth claim. All fresh local PG components and API
lifecycle pass with simulated Docker/provider choices, not actual containers
or model competence. See [PostgreSQL contract](postgres-compatibility.md).
