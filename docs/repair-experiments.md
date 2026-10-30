# Repair experiment development status

The target is one approved aggregate allowance across fresh repair attempts, with independent evaluation and no ground-truth feedback. This is not multiple unrelated paid runs or a model-swapping demonstration.

## Implemented locally

- Durable ledger with one OS owner, immutable identity/bounds, reservation-before-provider-effect, exact-once settlement and STOP on unknown billing outcome.
- Aggregate USD, call, input+output token, engine step and elapsed-second limits.
- Durable zero-provider-call attempt claims prevent namespace reuse after restart. Restart is refused before factory/reset effects, not treated as automatic resume. An optional immutable reset commitment can bind before all effects and cannot change across reopen; the finite stateless CLI binds the scenario and agent source before preparation.
- A separate explicit `maxTotalTokens` scenario field / `max_total_tokens` operator-approval field. The existing `maxTokens`/`max_tokens` remains the per-reply cap. Legacy omission keeps the conservative derived total, not a larger allowance.
- A stable single-use approved-run claim independent of caller-selected history, in addition to the original history-local claim.
- Generic bounded loop with private attempt IDs and only `repair_not_verified` feedback.
- Mandatory independent reset callback in the experiment controller, invoked after setup and before baseline/fault/agent. Missing or failed verification stops without injection or agent execution and retains cleanup/evidence. The finite stateless CLI uses a narrower explicit callback below.
- Agent-container removal errors and channel/process cleanup timeouts fail unscored even after successful submit; they cannot turn into passing repair evidence. No diagnostics are read from a process whose exit could not be established.
- Full existing runner lifecycle repeated through a fresh backend/agent factory, phase budget charging, cleanup on budget exhaustion and evidence-before-retry. Tests use local HTTP and fake backends, not Docker.
- Independent current-container image readback for the single-app backend and service graph. Current observers and pinned ephemeral helper image IDs are checked too. Drift, missing reads and uncovered helper roles refuse. Contract-to-backend comparison tests pass with fake Docker. Data/source/agent-launch equality remains a separate unproven gate.
- A separate read-only logical SQLite reset oracle checks closed schema, all fixture rows and no extra rows/objects/files, with real local SQLite tests. Graph routing uses an owned read-only volume and pinned helper; fake-Docker tests pass. This is not a full volume hash or support for PostgreSQL/workload reset.
- Private fresh attempt-source materialization validates the complete scenario, exact policy bytes and selected project before copying outside the original project. Prior candidates are never reused/overwritten. Context cancellation is honored during source verification. Factory construction now receives the aggregate deadline and closes returned partial resources on failure.
- Reset contract validation for exact source, image and data identities. This validates a declaration/readback comparison; it is not complete backend enforcement.

## Finite disposable-app CLI contract

The explicit experiment flags now admit one narrow subset locally:
`custom_fault`, one process crash or environment configuration fault on one
app image or explicit app build, a command agent built once from at most 256 nonsymlink input files,
independent HTTP checks, and the basic `get_env`, `set_env`, `restart_app`,
`http_get`, `llm`, `submit` tools. Graphs, mounts, writable paths,
source/data/config adapters and stateful workloads are refused. Explicit bounded
read-only single-app HTTP baseline/repair sampling, including optional
during-repair observations, is admitted with fresh per-attempt counters and
durable sinks. It introduces no reset state; the complete workload declaration
is bound into the same immutable scenario digest. Expected fault-time failures
are observations, not failed grades; missing infrastructure/evidence stops
unscored. Optional single-app
exact authored-label diagnosis is supported with component `app`; this is
not semantic diagnosis judging. This does not
reduce the planned broader scope.

Image references are prepared automatically once and pinned to exact local IDs.
No manual pre-pull is required. Image-declared volumes and actual app mounts
refuse. Every attempt starts a fresh read-only app process on a fresh internal
network. The controller checks actual images, startup configuration, selected
resource/network topology and unchanged agent source before baseline and fault.
The first privately recorded baseline is compared to every later attempt; this
is a finite disposable-process contract, not arbitrary-volume or deterministic
application-behavior equivalence. Agent image is built once and reused by exact
ID. Preparation has a durable claim, consumes a step, respects remaining time
and is cleaned with run labels. Restart with the same identity refuses before
new preparation instead of resuming.

Example invocation after supplying your own supported scenario and aggregate
budget file:

```
korix run --project PROJECT --out NEW_OUTPUT_DIRECTORY \
  --experiment UNIQUE_LOWERCASE_ID --experiment-budget ALLOWANCE.json \
  --attempts 2 SCENARIO.yaml
```

The allowance needs positive `max_usd`, `max_calls`, `max_tokens`, `max_steps`,
`max_seconds`. Providing a file is not spending approval. Existing model-key
safeguards and operator approval still apply. The existing approved onboarding
path stays single-attempt and refuses nested experiments. No consumed approval
is restored or reused.

Verified locally: full CLI through concrete Docker backend, runner, private
reset readback, shared ledger, gateway and grading, with Docker responses and
agent process doubled. A failed attempt then repairs; build occurs once,
networks differ, evidence is durable and identity reuse causes no new build.
Mounts, config drift, image drift and cleanup uncertainty stop unscored before
a further agent. An additional optional CLI test substitutes the real pinned
Codex0.166.0 or OpenCode1.19.5 process for the scripted agent double: real MCP mutations/submission
reach the CLI gateway and independent simulated HTTP grading under the shared
ledger. Each actual-client CLI test deliberately submits without fixing on
attempt one, then repairs on a fresh second attempt; both use the same persisted
allowance and only one prepared agent build. `KORIX_CODEX_BINARY=/absolute/path/to/codex go test ./cmd/korix -run
TestStatelessCLIActualCodexClient -count=1 -v` reproduces it. The corresponding
`KORIX_OPENCODE_BINARY` and `TestStatelessCLIActualOpenCodeClient` cover OpenCode.
OpenCode uses a fixed opaque title to avoid automatic helper inference. Docker remains a
test double, and a local fake Responses endpoint chooses the repair. This is
actual-client plumbing, not autonomous model repair or live Docker acceptance.

## Still missing

- Complete independent data/snapshot reset readback through both Docker backends. Initial app launch now resolves a local image ID before starting (not a mutable tag), checks actual launched identity, and supports expected app/agent IDs. Graph accepts a complete expected image map and pins helper before effects. Tests use fake Docker. Missing reference images (including fixed helpers) are prepared by a separate single setup-time pull only after a healthy local list confirms absence; built or expected immutable IDs cannot trigger pulls. Launch still uses exact IDs. Failed preparation reports a registry/network/disk or identity blocker; no manual pre-pull UX is required. Dockerfile base-image acquisition remains part of the admitted build, not a cross-run build reproducibility proof.
- Broader controller factory integration and explicit experiment approval schema. Automatic resumption is intentionally refused.
- Full production reset/evaluation phase integration. `RunLoop` hooks are not proof of a backend implementation.
- Cross-language experiment wiring test runs real Python scripted clients, MCP, supervisor, StreamHost, shared durable ledger and independent local HTTP grading across failed-then-repaired fresh attempts. The process starter/backend are local test substitutes, not Docker or a vendor client.
- Real Docker and real client testing. Neither has been performed for this batch.
- Windows live verification of locking, atomic replacement and directory durability. Cross-platform source code is not live proof.
- Direct single-run CLI accounting remains per-run memory, not a stable experiment grant. Use of the durable ledger must not be implied for that path.
- Prometheus/Loki/Jaeger equivalents, full client protocols, expanded faults and benchmark integration.

Test claims must distinguish unpublished local code, published code, fake-provider/backend tests and live Docker/client/model proof.


Private reset startup configuration now has independent container readback:
image, admitted environment, entrypoint, command, user and working directory.
Ownership is checked against the fresh run labels. Per-attempt labels and env
order do not change the private digest; env value or command order does. The
optional configuration map participates in the immutable reset-contract digest
and requires its own explicit independent verification. This remains partial
proof: it does not attest writable volumes, network topology, process state or
later agent configuration, and does not enable retries for stateful cases.


Selected actual runtime topology/resource reset hashes are also available.
They normalize only exact fresh run-owned network and named-volume prefixes;
logical mount names, destinations/access, resource caps, image and isolation
settings remain in the digest. Host/external networks and bind mounts refuse.
The backend first checks actual container ownership. Contract topology maps
participate in immutable binding, and older partial verification calls refuse
when topology was declared. This is not whole-network policy verification,
observer coverage, volume-content verification or process reset proof. Stateful retry
CLI remains closed.


### Optional diagnosis/repair inner ceilings

`agent.phases.diagnosis` and `agent.phases.repair` accept `maxCalls`,
`maxLLMCalls` and `timeout` (for example `30s`). These are optional inner limits,
not additional spending or experiment allowance. The overall agent duration,
per-run calls, broker caps and aggregate ledger still apply. Diagnosis bounds
require the declared diagnosis workflow. Zero leaves that particular inner
limit unset, without changing outer bounds.

The actual agent host starts phase clocks before process launch. A successful
diagnosis submission transitions once to repair and starts its inner clock;
correctness is still withheld. Exhaustion does not auto-submit, unlock repair,
reset the overall clock or retry inference. In-flight gateway calls use the
phase deadline. Model billing uncertainty still stops through the broker. This
is explicit controller phase accounting on one sandboxed process, not separate
vendor-specific phase sessions or an automatic diagnosis allocation policy.


`agent-phase-usage.json` is durable controller evidence with phase counters,
inner limits, transition/submission state and stopped status, without prompts,
diagnosis values, application output or keys. `observed: false` means explicit
inner phase accounting was not active; zero counters then must not be read as
proof that no tools/model calls happened. Counters include refused inner-bound
attempts, while model reservations remain independently authoritative.


Reset topology evidence now independently includes selected app/control network
policy (owned labels, bridge/local identity, internal/attachable/ingress/IPv6,
options and IPAM driver/options). Fresh generated IDs/subnets/addresses are not
hashed. This is not complete IPAM allocation, firewall, network-membership,
observer-container, or named-volume contents verification. Standalone Docker
checks its app network; graph checks both app/control networks. Actual policy
drift changes the private contract identity. Full arbitrary-app retry release remains closed.


The alternate HTTP agent host now treats an unconfirmed launcher stop as an
unscored environment failure even after submission, matching the production
stream host's fail-closed cleanup rule. This is local lifecycle test evidence,
not proof that the HTTP host has a production container transport.


Provider usage evidence now retains nullable measured input/output/total token
sums, count of token-measured calls and `tokens_complete` independently from
`cost_complete`. Explicit provider-reported zero remains zero; absent token
measurements remain null until any call is measured. If only some calls are
measured, totals cover those calls only and completeness remains false. This
does not add cache/reasoning breakdowns or trust vendor logs as authoritative
billing. The aggregate ledger still conservatively retains token reservations
when a provider omits token usage; reporting does not expand any allowance.


JSON-config reset evidence now has a distinct read-only logical helper: exact
flat declared values, no missing/extra keys and no extra volume-root files.
Symlinks, hardlinks, duplicate JSON keys and oversized files refuse. Actual local
file tests verify nonmutation, and graph fake-Docker tests verify owned readonly
volumes, pinned helper image and required helper cleanup. This is separate from
container environment/command configuration and still not a byte-level whole
volume snapshot. It does not enable production retries.

## Reopen recorded experiment evidence

`korix inspect-experiment --out EXISTING_OUTPUT` reopens the retry summary and
bounded per-attempt results without Docker, credentials or provider calls.
It rejects unsafe/symlink artifacts, path/sequence violations and inconsistent
recorded verdicts or cleanup. Missing attempt results are explicitly incomplete,
not successful verification. It emits only a closed summary and omits prompts,
trajectory, app configuration and diagnosis labels. This is local evidence
inspection, not a new live runtime/billing/reset or model-quality check.

Experiment inspection also reopens per-attempt broker usage. Aggregate
provider-reported cost/calls and tokens stay null if any required artifact or
measurement is missing/incomplete. An explicit provider-reported zero remains
zero. No client-reported zero is substituted for unknown billing or tokens.
This summary does not reopen or change the durable spending allowance.


### Single-app diagnosis then repair

The finite experiment CLI can now declare `diagnosis: {component: app, cause:
<private-authored-label>}` and include `submit_diagnosis` in the agent catalog.
One candidate is frozen per fresh backend. Mutation/submission stays locked
until diagnosis submission; the receipt withholds correctness. Independent
HTTP repair and exact-label diagnosis remain separate grades, and either
failure can consume another bounded fresh attempt. No private label enters
the agent catalog, retry feedback or public inspection summary.

The actual pinned OpenCode/broker/public CLI test repairs both simulated
attempts but gives the wrong diagnosis first and matching diagnosis second.
It verifies six calls under the shared durable allowance and recorded90 tokens.
Docker responses and provider inference are substitutes, not real Docker or
semantic-model acceptance. Completed-but-wrong diagnosis is a grade failure,
not an execution error. The CLI clears prior result state before decoding each
attempt so omitted success fields cannot retain the previous failure reason.


### Explicit app build input

Finite experiments also accept one explicit `app.build` context. The complete
bounded nonsymlink app context is snapshotted before any build, bound into the
durable reset identity, materialized privately, built once and read back as an
immutable image. Agent build uses the same bounded-snapshot helper. Every
attempt launches the already prepared app image, never rebuilds from a changed
working tree, and verifies both original context digests before agent effects.
App ports come from the original build declaration. Image-declared volumes
remain refused even when introduced by the build. The build itself can access
its normal builder network, just as the explicit agent build can; image identity
means the same built artifact across attempts, not reproducible external build
dependencies. Real builder/runtime acceptance remains unverified here.

### Pinned authored incident recipes

The same finite experiment path accepts an `incident_library` declaration only
when its pinned recipe resolves to this supported single-app environment fault
or process-crash contract. Compatibility still requires baseline, independent
injection confirmation, symptom and repair grading on every attempt. The
original incident recipe and binding remain recorded per attempt; its fidelity
statement is preserved. Graph/resource/data/source incidents still refuse
rather than silently mapping them to a different failure. A config incident
retry is locally tested for both image and explicit app-build input using
Docker/process doubles. No added incident or production-postmortem parity claim.

Recorded experiment inspection also exposes the separate diagnosis verdict and
closed phase counters when present. It does not expose submitted/expected
labels or private prompts. Missing phase artifacts remain absent rather than
manufactured counters. These remain recorded observations, not fresh checks.

### Explicit actual-OpenCode Docker acceptance target

A separate opt-in target now exercises the packaged pinned client through the
real Docker build/run path and a controller-local scripted fake provider:

```sh
KORIX_RUN_LIVE_OPENCODE=1 go test -tags dockerlive ./cmd/korix \
  -run '^TestLiveOpenCodeFiniteExperimentCLI$' -count=1 -v -timeout 20m
```

This target builds the fixture app and the small pinned-client image, so it can
download normal builder dependencies plus the fixed hash-checked OpenCode
archive. It never reads a real provider key or sends paid inference. The
controller-local HTTP fake is reached only by the controller broker; the agent
still has `--network none`. It expects failed first grading, a fresh repaired
second attempt, all lifecycle/cleanup evidence, three provider calls and45
recorded tokens. It is excluded from ordinary tests and skips without the
explicit environment switch. Compilation/skip has been checked; actual
execution is NOT verified in the current restricted Docker environment. No
container isolation, vendor billing or model-repair quality claim follows.

Aggregate inspection totals are complete only for a normal verified-repair or
attempt-limit stop with every recorded artifact present. A reset, execution,
budget or evidence stop can have an additional consumed-but-unrecorded attempt;
its completed-prefix totals must not be presented as the whole experiment's
cost or calls. Those aggregates remain null, and complete-recorded-evidence is
false. The durable spending allowance is still authoritative for consumed
reservations. Actual unknown-billing CLI coverage verifies this distinction.

### Single-app log observation

Explicit `agent.tools: [..., logs]` exposes only this single app's last100 log
lines, at most8192bytes, through the existing bounded Docker log reader and
best-effort credential filter. No service/host/path/follow/line-count selectors
are accepted. Logs remain untrusted private app data, and enabling this tool
means those observations can enter the configured model's context. Filtering
is not a guarantee arbitrary app logs contain no secrets. Graphs must still use
`service_logs` plus explicit `allowedServices`; `logs` is refused on graphs.

An actual-OpenCode finite CLI test observes filtered app logs in both fresh
attempts through the controller, verifies the next inference receives the
observation but not the test credential, and accounts six fake provider calls
and90recorded tokens, including the explicit app-status observation. This adds real client/controller routing, not live
Docker, telemetry history, metrics-stack or semantic diagnosis-quality proof.


`app_status` is a separate explicit single-app observation with no arguments.
It returns running/status/exit code only, without Docker IDs, host paths, app
configuration or caller selectors. It is available through the same native
broker/MCP catalog and finite CLI. Graphs continue to use scoped
`service_status`. Actual OpenCode status/logs/repair retry coverage verifies
both observations enter the next model context under the same shared budget.
This is one current Docker state observation, not readiness, health history,
CFS throttling evidence, Prometheus or OpenTelemetry.

### Single-app resource observations

Explicit `app_metrics` returns one numeric Docker CPU/memory/process sample and
configured limits, bound to the controller's app name, managed/run/app-role
labels and immutable container ID. It accepts no selectors. The production
reader bounds both streams and refuses malformed, oversized, stopped or wrong-
owner samples. Zero CPU quota or nonpositive PID limit means unlimited, not zero
capacity. This is not Prometheus, historical monitoring, CFS throttling evidence,
or a live Docker acceptance claim. Compose graphs retain scoped
`service_metrics`, including their finite-limit requirement. Native MCP catalog
and gateway use the same no-argument contract. Actual OpenCode and reviewed
mini_sre scoped-loop public CLI tests consume the observation through a local
fake provider with Docker response doubles, then retry with fresh resources.

The finite CLI's pinned `service-process-crash/1` incident has actual OpenCode
and reviewed mini_sre scoped-loop tests: Docker doubles transition running to
exited137 after SIGKILL, independent HTTP/liveness grading fails a no-repair
first attempt, a fresh second attempt repairs through `restart_app` (Docker
`start` for stopped container), then independently passes. Each attempt retains
incident provenance and reset evidence; usage remains 3 local fake-provider
calls/45 tokens under the shared allowance. This proves protocol/lifecycle and
grading through response doubles, not an actual signal, restart or Docker
sandbox. The recipe is an authored crash archetype, not a production-postmortem
reproduction.

The `dockerlive` opt-in acceptance suite now also has
`TestLiveMiniSREFiniteExperimentCLI`. It requires
`KORIX_RUN_LIVE_MINI_SRE=1`, exact `KORIX_MINI_SRE_SOURCE`, and
`KORIX_MINI_WHEELS`, then builds the offline scoped package and real app before
running the finite failed-first/repaired-second experiment with a local fake
provider. Like OpenCode's target, it is compiled/skipped here, not executed or
counted as passed acceptance. It is not a model repair-quality test.

Recorded inspection now includes a private-safe independent-grade projection
for each attempt: baseline, after-injection and final/preservation weighted
scores, recorded check/error counts, fault manifested flag, and applied/recorded
injection counts. Check names, definitions, messages, bodies, injection evidence
and private labels are omitted. An absent verdict or score is null, never a
manufactured zero. Malformed/out-of-range scores refuse inspection. This remains
recorded evidence, not fresh grading or statistical agent ranking.

`korix compare-recorded-experiments DIR DIR [DIR ...]` reopens 2..5 recorded
experiments without Docker or model calls. It preserves input order and presents
recorded outcomes, retry counts, private-safe independent grades and available
aggregate usage side by side. Same-directory aliases, unsafe or inconsistent
artifacts refuse the whole result, not a partial comparison. `comparable` is
always false: this does not establish equal app/source/image/fault/check/budget
or model conditions, repeated independent trials, statistical ranking or a
winner. Missing/incomplete usage stays null; retry counts are not success rates.
This complements `compare` rather than bypassing its model-execution gate.

The native packaged-loop public CLI also exercises missing provider cost/usage:
one attempted inference stops the persisted allowance, no repair/reset retry or
stable-identity restart effects follow. A separate declared two-sample stability
window verifies independent constraints after repair and records its measured
sample counts. Private-safe inspection includes typed stability booleans/counts,
rejects incomplete successful sample counts, and omits arbitrary elapsed text.
These remain fake-provider/Docker-double checks, not billing or sustained live
production reliability proof.

A native packaged-loop preservation variant proves that making the primary
HTTP symptom pass is insufficient: first attempt changes config so the serving
check recovers but a private unrelated preservation check fails, therefore the
attempt fails. Fresh second repair preserves both and passes. The preservation
path/name never enters model input; inspection records only its score/counts.
This is an authored Docker-double example, not arbitrary data-preservation proof.

Sustained independent checks stop immediately on an infrastructure-unknown
observation. A later healthy sample cannot erase a lost Docker state or exec
transport observation and turn the attempt into a scored pass. The runner
retains `check_infrastructure_error`, excludes the attempt and still tears down.
Known application failures can still restart the declared sustain window;
this change does not classify ordinary application flaps as infrastructure.

Single-app `set_env` requires exactly an environment key and an explicitly
present value, including an intentionally empty value. Keys use the same
bounded identifier syntax as scoped service writes; values are at most4096
bytes. Missing values, extra selectors and oversized values refuse before
mutation. This closes a schema mismatch between native/MCP clients and the
controller rather than relying on a client's argument validation.


### Receipt and routing integrity

Provider receipts with duplicate JSON fields, multiple choices or overflowing
usage counters stop before a reply can become an action. Unknown billing closes
the shared allowance. Confirmed standalone per-run cost overage is retained as
known evidence but stops further model calls and withholds its action reply.
Prices and caps must be finite. HTTP and pipe tool frames reject duplicate
selectors, null argument values, trailing objects and unknown fields before
effects; malformed authenticated HTTP requests consume the call allowance too.

Read-only finite workload joins are covered by the actual pinned Stratus graph
and native reference process tests, each with failed-first/repaired-second
independent grading. Docker and provider behavior remain local substitutes.
This is not general workload generation, a Prometheus/Jaeger pipeline, stateful
reset support or live Docker/model acceptance.
