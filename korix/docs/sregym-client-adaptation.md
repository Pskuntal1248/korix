# SREGym client adaptation review

Review source: SREGym mirror pinned at `ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d`. This is a targeted implementation/dependency review, not a claim every line or transitive dependency has been audited.

Observed upstream repository: https://github.com/SREGym/SREGym
Observed client index: https://github.com/SREGym/SREGym/tree/main/clients

All 15 requested families remain in scope. No Kubernetes is an architecture constraint, not a functional scope reduction. A generic command container or this catalog alone does not implement these integrations.

| Family | Inspected source / dependency | Docker-native work still required | Verified Korix status |
|---|---|---|---|
| autosubmit | 34-line requests polling/submission helper | Vendor/upstream conductor protocol is not exposed; native automatic submission remains explicitly negative control | Actual pinned upstream automatic_submit loop through explicit scoped-controller port, policy/step refusal and independently failed negative control verified; no upstream HTTP/Docker compatibility |
| claudecode | CLI wrapper + driver; Anthropic key or OAuth; stream/session usage | Anthropic Messages/provider bridge, scoped MCP tools, remove hosted network tools, pinned CLI. Vendor executable use remains separate from MIT wrapper reuse | Exact MIT wrapper/driver bundled/hash-verified; actual deduplicated usage parser adapted via in-memory port. Documented Messages/SSE common-broker facade passes local protocol-fixture fresh-retry and unknown-billing STOP; NOT actual Claude CLI compatibility. Historical fixture status; see official2.1.314 runtime/accounting checkpoint below for newer local-only evidence |
| claudecode_radar | Claude subclass, strict MCP config, host Radar/view proxy, fresh timeline DB | Radar is Kubernetes-native. Build a Docker topology/change/log/exec-equivalent adapter, preserving explicit non-equivalence | Exact MIT subclass/routing/view-proxy source bundled/hash-verified. Docker-native Radar-style MCP companion maps declared status/logs/metrics/config/restart and local timeline through controller policy; process/fresh-retry independent grading passes race against substitutes. NOT Radar wire/Kubernetes semantics or actual Claude+Radar runtime |
| cloudthinker | 1269-line driver + README; ct CLI, hosted workspace, real MCP connection, approvals/resume | Hosted workspace disclosure/authority, scoped remote tool route and isolated per-run state. Upstream explicitly not container isolated | Exact MIT wrapper source bundled/hash-verified without execution; integration missing |
| codex | CLI wrapper + driver; Responses-compatible custom provider; auth.json/API key; token logs | Live Docker/provider/model acceptance; helper binaries excluded, fallback metadata warning remains | Actual pinned0.166.0 CLI strict reusable Responses SSE to common broker/shared budget; independent retry and five public finite CLI variants pass race. Multipart tool output/full original initial context preserved. Small fixed-vendor build context and actual main-binary extraction/hash test pass. Controller-generation override, no live Docker/provider acceptance |
| copilot | CLI wrapper + driver; GitHub token or BYOK; OTel/session usage | Live Docker/model/provider acceptance, review controller-generation override against intended experiment, account/spending gate | Actual pinned1.0.105 CLI, strict reusable Chat SSE/controller broker/shared budget, independently graded retry and public finite CLI diagnosis/observations/crash/unknown-billing STOP pass race. Offline context/hash-verified vendor helper prepared. Explicit controller-generation override; Docker/model/provider acceptance unverified |
| cursor | agent CLI + driver; Cursor key; JSON output; upstream usage unknown | Real client MCP/bridge support check; unknown token usage must not become zero accounting | Exact MIT wrapper source bundled/hash-verified; actual bounded result parser/unknown usage port tested. Runtime integration missing |
| demo | Interactive scripted driver, file triggers, kubectl/MCP and staged submissions | Private bounded native trigger controls now available; upstream syntax/transport and live Docker acceptance remain missing | Native scripted/negative offline packages through finite CLI independently graded. Native next/skip/quit loop passes real-process gateway/budget tests; isolated pinned upstream parser helper tests only. Offline interactive package/public finite CLI and independently graded fresh-retry runner tests pass with simulated app/Docker. No full upstream driver or live Docker acceptance |
| geminicli | CLI wrapper + driver; Google credentials; settings exclude hosted tools; session usage replay | Gemini protocol bridge or permitted endpoint support, scoped MCP, pinned CLI, usage reconciliation | Actual pinned0.66.0 CLI strict reusable SSE bridge to common broker/shared budget, full native context and independent retry plus five finite CLI variants pass race. Explicit controller-generation override; image/provider/Docker acceptance unverified |
| harness | Artifact ID, stage prompt and token helpers; not itself an agent | Shared opaque IDs, stage protocol, unknown-vs-zero token schema | Actual exact-source identity/stages/token helper imports and atomic license-preserving support package pass local tests. Explicit opaque identity, scoped submit and unknown-vs-known partial usage; not a standalone agent or upstream HTTP submission compatibility |
| jev | Codex planning/review MCP; TypeSafe key, httpx/pydantic; kubectl snapshot | Additional model budget/disclosure gate, Docker snapshot adapter, planner separate from hidden grader | Actual pinned pure planning/review functions with scoped snapshot/evaluator/submission ports tested. Common-controller evaluator/MCP companion, offline license-preserving support package and real-process shared-budget fresh-retry/unknown-billing STOP tests now pass race against substitutes. Still no TypeSafe compatibility or live acceptance; not a standalone primary agent |
| mini_sre | Python loop, one bash command/reply, LiteLLM; mini-swe-agent MIT notice | Broker-backed model calls, container-local shell tooling with scoped controller interface; cannot grant host shell | Actual pinned-source run_stage/parser/session through scoped-command port, real controller broker/shared budget and public finite CLI diagnosis/repair/observations/crash variants verified. Offline source+hash-pinned-wheel package runs in clean local venv; no live image/shell/conductor compatibility |
| opencode | CLI wrapper + driver; multiple providers, local OpenAI-compatible config, export/session usage | Production streaming/provider bridge, account/usage reconciliation, Docker acceptance, helper-title inference budgeting | Actual pinned1.19.5 reusable launcher/strict bridge/real broker/durable budget/public CLI simulated failed-first/repaired-second + unknown-billing STOP pass race; fixed title removes helper inference. Small exact-vendor build context verified through CLI snapshot. No live Docker/provider/model acceptance |
| stratus | LangGraph diagnosis/mitigation/rollback, weak oracles, Prometheus/Jaeger/kubectl tools, two inference preflight calls | Port graph semantics onto scoped Docker tools; actual telemetry stack; rollback contract; broker every inference including summarizers/probes | Actual hash-pinned BaseAgent/State/StratusToolNode graph scoped port with real LangGraph, broker/shared budget/runner and public finite CLI diagnosis/observations/crash tests pass race against substitutes. Offline source+38 hash-locked wheels context, clean offline interpreter and packaged eight-variant CLI verified; no live image. Scoped staged workflow, fixed-service status/numeric/functional HTTP weak checks, value-free action telemetry and single-app visible-env rollback are implemented and locally joined. Source-led visible-env validate/retry workflow with reused summary helper now joins confirmed rollback and shared billing; full driver, upstream inference preflight/role transport, telemetry stack, workload generation and general rollback remain missing; native reference loop still not Stratus |
| tierzero | REST async hosted interaction; org key; remote MCP via tunnel | Explicit remote disclosure/account grant, scoped transport without broad public exposure, trustworthy billing and state isolation | Exact MIT driver bundled/hash-verified without execution; upstream not container isolated |

## Common integration gates

1. Package exact client/dependency versions with their licenses and per-client terms. Main SREGym is MIT; third-party CLIs, submodules and services are separate. `mini_sre` carries its own mini-swe-agent notice. Do not assume every downloadable dependency is MIT.
2. Preflight effects belong inside the same claimed allowance. Several upstream preflights make inference calls, including two Stratus calls. They are not free metadata checks.
3. Preserve full prompts, constraints and tool-call/result pairing during context management. No hidden diagnosis or grading text in repair feedback.
4. Provider-side remote tools can bypass container egress. Disabling local network alone does not prove containment.
5. Hosted platforms need their own authority, scoped disclosures and accounting. Do not pretend a host-launched REST client encloses the hosted platform in a Docker sandbox.
6. Actual vendor client and Docker tests are acceptance evidence. Protocol-only tests remain groundwork.

## Current shared adapter

`agents/korix_adapter` implements a small stdio MCP-to-controller-pipe endpoint, with separate inherited pipes, strict declared tool inventory, no arbitrary endpoint/credentials and fail-closed malformed responses. Unit tests plus a real subprocess round-trip pass. The local supervisor route is exercised by actual Go/Python process tests; pinned vendor-client packaging and production acceptance remain incomplete. Actual pinned Codex and OpenCode process tests now exercise its MCP/supervisor transport against local substitutes. This does not establish complete vendor compatibility or live Docker containment.


### Strict local Chat Completions transport (not vendor compatibility)

The supervisor accepts an optional `--chat-catalog /path/to/controller-catalog.json`.
It exposes `KORIX_CHAT_BASE_URL` and fixed `KORIX_CHAT_MODEL` only to its local
child. This is an explicit opt-in for a controller-owned pinned entrypoint, not
a generic remote proxy. It accepts nonstreaming text history with exact native
tool schemas and controller-fixed model/generation bounds, and refuses unknown
fields, duplicate JSON fields, parallel calls and unsupported options. Four
concurrent HTTP sessions maximum; the controller channel remains serialized.
The private controller socket must be owned by this process user with no group
or other permissions. No provider credential enters the child container.

Verified locally: real Python HTTP client -> bridge/supervisor -> actual Go
gateway/broker -> fake HTTP provider, with unsupported routing refused before
provider contact and the second valid call refused by the shared one-call
allowance. Missing client-visible usage is intentional, not zero usage; the
controller settles real usage. This does not establish compatibility with any
vendor CLI, streaming, Responses, Anthropic, Gemini, real network isolation or
live Docker. Those client-family requirements remain open.


### Pinned OpenCode route checkpoint

The exact1.19.5 linux-x64-baseline binary is hash-checked before the launcher's
version probe or execution. Private HOME/XDG state, fixed opaque title, pure
mode, scoped aliases and default-deny permissions are passed explicitly. A
separate exact-shape SSE facade preserves full system/task text and whole
call/result pairs, and uses the actual native broker for every inference.
Provider execution/accounting finishes before any SSE reply. Missing provider
usage closes the durable aggregate budget and prevents a second attempt or
restart effects in the actual-client public-CLI test. No client-reported zero
is used as usage evidence.

The small image-build context packages an exact verified vendor archive helper,
not an installer script from the vendor. Its files pass the finite CLI's
snapshot/materialization/hash readback without expanding safety bounds. The
actual Docker build/run and containment check remain blocked by runtime
availability. This is experimental integration, not SREGym parity or a model
repair-quality result. See `agents/README.md` for exact proof boundaries.


### Claude Code license distinction

Official `@anthropic-ai/claude-code@2.1.314` metadata says `SEE LICENSE IN
README.md`, not MIT. Native package notice says Anthropic PBC, all rights
reserved, with use subject to its legal agreements. Only install-scripts-off
package inspection and isolated `--version`/`--help` were performed. No sign-in,
key, inference or service use. Public commercial terms include restrictions on
competing products and reverse engineering; applicability to this adaptation
needs review before vendor executable/service use. This does not block copying
and adapting SREGym's licensed MIT wrapper source. Its exact wrappers are now
included under `agents/upstream_sregym`, including Claude Code and Radar.
SREGym's MIT license does not license the proprietary executable. No Claude package/binary is redistributed.
Sources:
https://registry.npmjs.org/@anthropic-ai/claude-code/-/claude-code-2.1.314.tgz
https://code.claude.com/docs/en/legal-and-compliance
https://www.anthropic.com/legal/commercial-terms


## Checkpoint scope accounting

Current catalog has12 versioned entries across10 incident IDs, not90 independent
incidents. Config-propagation and source-regression each have a v2 adapter, not a
new failure mechanism. Only the environment-config and primary-process-crash
recipes fit the finite public retry CLI. Explicit read-only HTTP workload sampling is now joined to those two finite recipes; it adds no incident mechanism. Other graph/data/source recipe contracts
have lower-level tests but remain excluded from that finite retry contract.
Parameter values and app bindings do not increase the independent incident count.

Telemetry currently includes scoped numeric Docker samples, bounded logs/status,
independent HTTP checks and optional stability samples. No Prometheus/Jaeger/OTel
pipeline, trace/span tools, historical metric alerts/correlation or calibrated
CFS throttling proof is implemented. Actual process tests and Docker response
doubles do not validate runtime containment, real provider billing or autonomous
repair quality. Opt-in OpenCode/mini_sre Docker acceptance targets are compiled
but not executed here.

The pinned upstream1512-path inventory is not all-file source-review coverage.
Review is targeted to core orchestration/evaluation/budgets, client entrypoints
and relevant helpers, with hash-verified exact mini_sre imports and autosubmit
loop. Many problem/config/asset files and transitive dependencies have not been
fully reviewed. All15 requested families remain scope, not implemented parity.


### Expanded local native audit, October30

Optional native tests were executed separately from the ordinary suite. Four
stale Docker test-double contracts were corrected: exact launched app/agent
image readback in graph/source/Node fixtures, and the required app-role label
in the CPU metrics fixture. Production enforcement was not changed.
Real local Python/Node/SQLite/HTTP processes now pass race groups for graph
source/API pass/fail/cancel/stability, acknowledged data, composite faults,
dependency/diagnosis, JSON and missing config, network isolation, CPU quota,
SQLite archive recovery/replay and Python/Node source repair. Docker calls and
provider decisions remain substitutes. The aggregate graph selection exceeded
the audit's90/100-second test timeout; isolated bounded groups passed instead.
PostgreSQL cases still require an unprovided server runtime and are skipped.
This does not expand finite retry CLI admission to stateful graphs or establish
live Docker, CFS throttling, autonomous model quality or paid billing acceptance.

### Copilot controller bridge checkpoint, October30 17:01

Pinned1.0.105 now has an explicit local bridge to the real Korix broker, not a
preselected fake-response provider. Complete initial client/system/task text and
tool-call/result pairs are retained, exact native tool schemas are matched, and
only scoped MCP aliases are exposed. The bridge finishes authoritative provider
accounting before sending SSE. Missing billing data closes the shared allowance
and blocks a fresh attempt and restart effects in the public finite CLI test.

The client emits temperature/top_p/penalty hints that Korix's current broker does
not expose. Both preparation and launch require explicit controller-generation
mode: hints are validated but controller/provider settings take precedence.
This is a documented experiment-mode difference, not native sampling parity.
Real client tests use simulated provider/app/Docker responses. No real provider
request, Docker image acceptance, containment or autonomous repair quality was
verified. Proprietary Copilot license permits limited unmodified redistribution
under stated conditions; it is retained, not relabeled MIT. Official package:
https://registry.npmjs.org/@github/copilot-linux-x64/-/copilot-linux-x64-1.0.105.tgz

### Gemini and full-client envelope checkpoint

Explicit `nativeEnvelope: full-client` enables64KiB initial/128KiB total native
history only when selected. Exact serialized provider body is capped256KiB;
other messages remain16KiB. Tool schemas/routing/JSON escaping are included in
reservation before provider effects. No financial/call/token allowance increase.
Context compatibility and affordability are separate gates, not inferred from
these byte ceilings.

Exact Gemini0.66.0 original449-file package is hash checked before execution.
The strict local SSE bridge preserves all original system/session/task parts and
paired function results, limits tools to scoped MCP, and uses actual controller
broker/accounting. Actual-client runner and public CLI diagnosis, observation,
process-crash and durable unknown-billing STOP tests pass race with substitutes.
Original temperature/topP/topK/thinking hints are validated but explicitly
overridden by controller-generation mode, not silently claimed equivalent.
Offline full-package context preparation exists; its96MiB package does NOT fit
the finite CLI's current narrow build-source bounds. No image build/run has been
accepted and no source-bound safeguard was increased for it.

Official package source:
https://registry.npmjs.org/@google/gemini-cli/-/gemini-cli-0.66.0.tgz
The package's Apache2 license and bundled third-party notices are retained in
prepared contexts. Optional native dependencies are not packaged here; PTY and
keychain equivalence are not claimed.

Jev core support imports only hash-verified pure question/guidance functions, not
upstream Kubernetes subprocesses, HTTP evaluator or conductor. Tests cover
planning without command execution, review refusal/replan, explicit diagnosis
labels and scoped submission receipts. Evaluator/account/billing transport and
end-to-end client remain unfinished. A callback test double is not production
integration.


## Licensed full-client source checkpoint

All 15 families' upstream client source is included unmodified under
`agents/upstream_sregym`, pinned to the commit above, with the upstream MIT
license and exact per-file hashes. `python3 -m korix_adapter.wrapper_bundle`
verifies all 102 files without importing drivers or running any external
program. Optional `--destination` creates an atomic verified source copy.
This supports licensed wrapper reuse, not compatibility by copying: direct
upstream execution would retain cluster routes, credentials, hosted effects,
automatic approvals and native subprocesses that Korix has not contained.
Do not run these drivers directly against Korix. Source-only families remain
source-only in the table. Proprietary executables are not included in this
bundle. No real provider or Docker test was run for this checkpoint.

## Product limits checkpoint

`korix_adapter.budget_profiles` produces nonexecuting SREGym-grounded plans for
all families. It requires explicit aggregate dollars, calls, tokens, steps,
time, model context and reply limit where upstream supplies none.
`agent.llm.productProfile: sregym-mini-sre` permits an explicit reply ceiling
up to 65536, instead of the legacy 8192 ceiling, but requires explicit calls,
reply and aggregate tokens. It does not increase financial limits or authorize
a run. All-family running stage/retry/profile mapping is still incomplete.

`agent.llm.nativeEnvelope: full-client` permits 64KiB initial and 128KiB total
native history with exact 256KiB serialized provider-request cap, including
tools and escaping. Legacy envelope defaults stay unchanged. Requests still
reserve their full cost before effects and STOP on unknown billing.


### Running mini-sre product controls

The explicit `sregym-mini-sre` profile now also requires positive controller
agent time (up to1800s) and explicit maxSteps. The running scoped port uses
min(80,maxSteps) commands,3 wrap-up calls and the fixed monotonic controller
deadline. Wrap-up calls do not get free budget and cannot force submission.
The image supervisor timeout follows that bound. Unprofiled port defaults remain
8 commands/20s. All other families' stage/retry mapping is still incomplete.


### Jev scoped controller companion

`korix_adapter.jev_mcp` now exposes planning and reviewed submission as a
companion stdio MCP endpoint using the pinned pure upstream functions.
`korix_adapter.jev_package` builds a small atomic offline support package with
the original MIT license; no installer, Docker or model effect occurs.
Evaluation goes through the existing controller broker/shared allowance with
40-call additional ceiling and no automatic retry. Invalid/refused/unconfirmed
operations permanently stop that endpoint. Advice never executes candidate
commands; authored labels/actions remain separate from hidden independent grade.
Client usage is unknown, never the pure-core internal placeholder counts.
This is a common-controller semantic port, NOT TypeSafe provider equivalence.
The scoped snapshot is app status, not the upstream Kubernetes snapshot.
Real local process/MCP/broker tests cover scripted failed-first/repaired-second
independent grading and unknown-billing STOP; provider/app/Docker are substitutes.
Connecting this companion into every vendor launch/config is still missing.


### Claude/Cursor licensed pure wrapper ports and Messages groundwork

`wrapper_ports` extracts only exact pinned wrapper accounting/parsing methods.
Claude last-message-update dedup runs on bounded in-memory transcript data,
without filesystem discovery or vendor execution. Inclusive counts with absent
cache measurements remain unknown; known subtotals are labelled separately.
Cursor's original final-result parser runs through an in-memory output port and
its unknown token counts remain unknown. Neither client report settles billing.

`claude_bridge` implements a narrow documented Messages/SSE shape with only
exact scoped MCP schemas, one call at a time, full labelled initial context and
whole call/result pairs. It explicitly selects controller model/generation
bounds. Thinking, server tools, helpers, context edits and unknown fields refuse
before inference. Usage stays absent rather than fabricated. Local protocol
fixtures pass process/supervisor/broker/shared allowance/independent retry tests
and unknown-billing STOP. This does NOT establish actual Claude Code request
compatibility; no Claude vendor binary was executed for this protocol work.
Vendor CLI use remains separate from licensed MIT wrapper adaptation.
Official protocol/documentation references:
https://platform.claude.com/docs/en/build-with-claude/streaming
https://code.claude.com/docs/en/cli-reference
https://code.claude.com/docs/en/env-vars


### Docker-native Radar-style companion

`radar_mcp` exposes only declared topology, status, logs, metrics, visible config
changes, restart and local action timeline through the same scoped controller.
Fixed run/service IDs cannot widen discovery. No kubectl, arbitrary exec,
apply/delete, cluster credentials, host Docker socket or hidden grading exists.
Config values never enter the timeline; unknown/refused effects stop the port.
This deliberately differs from Radar's upstream Kubernetes interface and is
not a drop-in wire-compatible Radar server. Unit/MCP and real process/shared
step allowance/independent fresh-retry tests pass against substitutes. It is
not connected to the held actual Claude client and has no live Docker proof.

### Upcoming runtime check

After the safe apply/check/local-commit step, the operator can run:

```sh
python3 scripts/verify-runtime.py --real-docker
```

This is a separate REAL-Docker check, not something the apply script performs.
It builds/starts bundled disposable fixtures, may pull images, and consumes
local CPU/disk/network. Its fixed test selection uses local scripted providers,
no real model API keys or paid inference; optional client/paid environment
flags are removed. It covers Docker backend/config faults/native incident
routes/bootstrap, not all15 clients or autonomous model repair quality.
The command and selection were tested with subprocess substitutes and its
build-tagged targets compiled; it has NOT been run against real Docker here.
Paid model testing still needs its separate existing reviewed grant/setup.
Do not reuse the historical `scripts/korix-paid-run.sh` as a fresh approval.

### Optional actual-client real-Docker targets

Build-tagged finite-CLI targets now also exist for Codex, Copilot and Gemini.
They use actual pinned archive download/build plus real Docker, but inference
is still a local scripted provider, not paid or autonomous model acceptance.
These targets are NOT run by the default runtime command and have not been
executed here. Each requires explicit `KORIX_RUN_LIVE_CODEX=1`,
`KORIX_RUN_LIVE_COPILOT=1` or `KORIX_RUN_LIVE_GEMINI=1` plus a reviewed immutable
`KORIX_LIVE_CLIENT_BASE` (Python3 linux/amd64, glibc for Copilot, Node20+ for Gemini).
Do not use the placeholder base strings in substitute tests as real images.

Example after preparing that real base, from the existing repository:

```sh
KORIX_RUN_LIVE_CODEX=1 KORIX_LIVE_CLIENT_BASE=YOUR_REVIEWED_IMAGE_AT_SHA256 go test -tags dockerlive -count=1 -timeout 20m -v -run '^TestLiveCodexFiniteExperimentCLI$' ./cmd/korix
```

The literal placeholder above must be replaced with a real reviewed immutable
image reference. The package refuses malformed/unpinned bases. The test starts
only labelled disposable fixtures and verifies independent failed-first,
repaired-second outcomes and shared call counts. A skipped target is not a pass.


## Continuation after stable1754 handoff

The opt-in `sregym-stratus` product profile now maps explicit controller
maxSteps/deadline into the running base graph and package supervisor. Stage
steps are min(20,configured_steps,controller_maxSteps); agent time is bounded by
the explicit controller time, up to1800s. Explicit model call/reply/aggregate
token limits are required; the legacy reply ceiling and dollar allowance do
not increase. This is base-graph mapping, not full driver/10retry/rollback parity.
It is a continuation checkpoint and is not in the stable1754source/1756apply
user-test package. No vendor/hosted/paid execution changes.

`companion_config` now prepares private atomic stdio MCP launch entries for Jev
and Radar-style companions using fixed verified source/module/catalog paths,
opaque scope and the supervisor's private socket. It never starts a process,
connects to a socket, changes a vendor account or grants spending. Symlink,
non-socket, unsafe scope and missing prepared dependency paths refuse. The
operator-owned approved launcher must still merge these entries and supply its
socket; this does not imply observed vendor support or actual-client wiring.

`stratus_oracle.StatusOracle` reuses the exact pinned `OracleResult` class for a
Docker-native weak status observation. Fixed single-app/service controller
routes and an explicit monotonic sustained window are bounded by the existing
deadline. Refused, malformed or unavailable status is unknown, never a pass.
This is only running/health status advice, not HTTP workload correctness,
Prometheus silence, Jaeger traces or final independent grading. It cannot
submit/rollback and is not yet wired into the full Stratus driver. No claim
that a running container proves the incident fixed.

### Mac fixture reconciliation, October30 20:10

Owner-reported Mac results confirm the asynchronous agent-container startup
race and a passing bootstrap baseline after explicit capacity policy and
Flaskr writable `/tmp` profile changes. These are owner reports, not runtime
runs executed here. Unpushed local changes must be inspected before publishing
or merging this private source.

The live native scripted fixture now uses complete call/argument pairs and
submits diagnosis before the first mutation when the scenario requires it.
Ordinary tests exercise that sequence through the real gateway. Fixture-only
`maxTotalTokens: 200000` covers serialized request/schema reservations with
`maxTokens: 512`; original call/dollar caps remain unchanged. This changes no
paid-run authority. The full live native batch has not been rerun here.

Pinned upstream Stratus `stratus_agent/driver/driver.py` runs diagnosis, creates
a summary, waits for the conductor's mitigation stage and then launches repair.
That is staged orchestration, not proof of the same per-tool mutation guard.
`tools/kubectl_tools.py::_call_mcp_with_retry` retries MCP connection failures
once with a new client, then returns an error string carried in a ToolMessage.
`mini_sre/tools.py::run_command` returns a command's exit code and stderr.
Korix's HTTP observation currently differs: `dockerbackend.HTTPGet` returns
HTTP transport errors, gateway maps them to `ok:false`/502, and the native
client stops. Crashed-app EOF handling is deliberately unchanged pending
retained state/transport evidence. Upstream retries do not authorize repeating
uncertain effects; its workload oracle's unavailable403-as-success behavior is
not copied.

### Observation deadline and recorded-evidence integrity

Weak status, numeric and HTTP oracles now latch unknown when their absolute
observation window expires. A late healthy response cannot authorize another
sample or a fresh deadline. Invalid configured windows fail before observation;
known unhealthy responses remain known failures. This is a local scoped STOP
contract, not a change to transport EOF handling or upstream retry semantics.

Experiment inspection rejects duplicate field names, including case-folded Go
field aliases, nonfinite numbers, excessive nesting and trailing JSON values
before projecting any result, usage, phase or loop receipt. It does not silently
choose the last of conflicting success or billing fields. Null measured usage
remains unknown. Inspection is local evidence, not runtime or billing proof.

The same case-alias refusal and JSON nesting bound now apply before Go-native
provider reply decoding and read-only provider key-limit metadata decoding.
Gateway mutation requests reject case aliases before dispatch. Null remains
permitted only where the typed receipt contract gives it meaning. This is a
conservative ambiguity refusal, not silent key normalization or cost recovery.

## Reference-led running budget correction

Pinned upstream configs, not graph recursion settings, define Stratus's stage
limits: diagnosis20, mitigation20, rollback20; mitigation retries10 with
`retry_mode: validate`. They are reused unmodified in prepared packages and
hash-verified before use. `budget_config` reads just the budget fields from
those exact licensed files. BaseAgent counts a tool round in
`post_round_process`; Korix currently permits one tool per model reply, so its
20 rounds also mean20 tool calls. Upstream permits batches and can infer again
for forced submission; those are distinct behavior, not free extra calls.

`main.py --agent-timeout` defaults1800 seconds for the combined attempt. The
Stratus package and workflow now default1800 instead of the earlier290-second
local smoke timeout; an explicitly configured shorter deadline remains shorter.
Controller aggregate dollars/calls/tokens/time and stage bounds still win. This
changes available product runtime, not approval to execute or spend.

The prior31-message local graph limit could stop the20-round product stage
before its tool budget was used. It now permits the exact complete history for
its configured stage rounds (2*rounds+1 messages), still under the same byte
and serialized model-context/affordability bounds. No task or tool result is
truncated. A real pinned graph test now reaches and submits on round20.

Not yet mapped: Stratus's10-attempt validate/rollback driver, two-call preflight,
diagnosis and retry summaries and alert-oracle submission reserve. The current
package manifest explicitly records running_retry_attempts1. No retry parity
or full-driver completion is implied by reusing the stage configs. Korix's
aggregate accounting has no single upstream SREGym equivalent; it remains an
additional owner spending boundary, not a replacement for family controls.

### mini-sre shared attempt and diagnosis port

Prepared mini-sre now selects staged execution when the fixed catalog includes
`submit_diagnosis`. It calls the exact licensed upstream `diagnosis_deadline`
and `run_stage` functions: one monotonic attempt deadline, diagnosis at2/3 of
that deadline, mitigation using the remaining time, one shared Session and
Transcript and continuous model-call/command-record offsets. An early diagnosis
finishes early without reserving unused time. There is no fresh1800s mitigation
allowance. During diagnosis, the scoped command port refuses mutation before
controller-accepted diagnosis submission. Stage exhaustion without accepted
submission stops the run. All inference including wrap-up remains on the same
controller budget; unknown/refused inference is not fed into upstream retries.

This is reuse of upstream Python control flow, not a second Go scheduler or a
new ledger. The local status port translates only accepted controller stage
transitions. It does not manufacture an upstream HTTP submission receipt.
Catalogs without diagnosis retain mitigation-only operation. Default real
product limits still require the explicit `sregym-mini-sre` controller profile;
legacy test-port limits are not advertised as SREGym defaults. The fixed scoped
command transport does not execute bash or implement conductor HTTP semantics.
The controller's tool timeout remains authoritative rather than a shell process
kill. Actual model/API hard deadlines and native shell acceptance remain open.

mini-sre's explicit product profile now maps its660s upstream API hard deadline
through the broker and the model-only gateway timeout. Non-model tool timeout
stays30s; the whole-attempt and phase context can cut either short. The private
Python model/controller socket waits at most665s (or configured attempt+5s),
so its old30s default cannot silently cancel an otherwise admitted long model
call. This controller route uses a nonstreaming hard timeout, not upstream's
600s streaming-read plus660s hard-deadline implementation. No provider retry
is added. Other families' model timeout mapping is not inferred from mini-sre.

### Native CLI wrapper budget comparison

At the pinned revision, `codex_agent.py`, `copilot_agent.py`,
`geminicli_agent.py` and `opencode_agent.py` run their child then call
`process.wait()` without a child timeout. Their driver300s ready-stage polling
is not a model-call time limit. The runner's1800s attempt deadline is the outer
control. These wrappers do not set a shared model-call, dollar or per-reply-token
allowance. Planning now names these exact wrapper/driver paths and leaves those
unknown limits null instead of pretending that300s or mini-sre65536 applies.
Korix's explicit per-family profile already passes the controller attempt time
to both supervisor and local CLI, but its provider's30s per-call timeout remains
a separate difference for these families, not established upstream equivalence.
Vendor-native internal retries/compaction/tool behavior are another acceptance
gate. A wrapper's absence of a cap is not authority for unbounded spending.

Controller `maxSteps` counts model and tool requests, whereas mini-sre80 commands
and Stratus20 rounds are family work units. A staged mini-sre attempt can consume
80 commands in each stage plus wrap-up/model-format calls; a staged Stratus run
can consume20 rounds per stage plus helpers. Explicit aggregate call/step/token
allowance can stop either earlier. Planning profiles describe target product
limits, not a promise that a tiny test allowance funds their full envelope. Do
not relabel aggregate gateway steps as upstream command/round units or silently
increase an approved allowance to make a target fit.

### Reused Stratus diagnosis-summary helper

Opt-in staged `--diagnosis-summary` reuses the exact licensed
`mitigation_agent.py::generate_run_summary` function and
`diagnosis_agent_prompts.yaml::diagnosis_summary_prompt`, hash-verified and
copied unmodified into the offline context. Only that helper is loaded; its
upstream backend/Kubernetes imports are not executed. A small backend port
sends the helper's system/human messages as a labelled prompt envelope through
the same `llm` controller channel as the stages. That serialization is a named
difference from direct upstream typed messages, not prompt-role parity.

The helper runs after accepted diagnosis and before repair, on the same channel
and aggregate allowance. It cannot inspect hidden diagnoses or grader evidence;
its output remains a model claim. It cannot submit or reset. Unknown/refused
helper inference stops before repair, without retry. Complete-context and
existing response bounds apply without task truncation. It is opt-in so this
additional inference is explicit, not silently charged to an old test profile.
Local pinned-graph pass/refusal and packaged source tests validate this route;
full upstream driver and real provider/billing acceptance remain incomplete.

### Known stopped-app HTTP observation

A failed HTTP connection alone is still unknown and stops the agent. Following
that failed read-only connection (without retry), the backend can now read a
fixed bounded Docker state projection for the controller-selected app. It must
verify a full container ID, exact current image, managed/app/run ownership
labels and explicit coherent running/status/exit fields. Only current
`running:false` with `exited` or `dead` produces a known app-state observation:
`{"kind":"app_state","reason":"app_not_running","running":false,"state":"exited","exit_code":137}`.
There is no HTTP status/body, invented503 or passing repair verdict. A real
HTTP response keeps its prior bounded status/body/truncated schema.

Running-container EOF, missing/ambiguous ownership or state, image mismatch,
inspect failure, caller cancellation and partial HTTP body remain errors. No
HTTP retry, automatic restart or model inference is performed by observation.
The native agent can reason from the known stopped state and explicitly call
restart; weak HTTP oracles classify it false, not unknown or healthy. Existing
checks already distinguish stopped app from infrastructure using their Stopped
hook. This new scoped tool receipt follows that distinction but verifies its
own current ownership/state rather than trusting earlier fault-injection text.


### Source-led validate/retry workflow, visible-env-only

`korix_adapter.stratus_package --validate-retry --http-contract '{"path":"/","status":200}'`
selects a separate, explicit workflow. It requires a catalog limited to visible
environment read/write, primary status, fixed HTTP, optional logs and both stage
submissions. Broader catalogs refuse before effects. The packaged source still
includes the original license and hash-verified BaseAgent, state, tool node,
20-step configs, summary helper and diagnosis/retry summary prompts.

The control flow follows pinned `driver.py` validate mode: diagnosis, diagnosis
summary, mitigation, public weak checks, then failed known checks trigger LIFO
confirmed rollback before a reflected retry. The configured upstream maximum is
10 mitigation attempts; `--max-attempts` can lower it. All graph calls, summaries,
observations, readbacks, restores and retries use the same existing controller
and experiment allowance. No retry gets a new money/call/token budget or time
window. All stages share one bounded deadline, up to the source default1800s.

Only confirmed existing visible-env writes are reversible here. A restoration
checks current value and exact readback before popping its journal. Unknown
observation, transport, billing, write, readback, drift, restore or summary stops
without another mitigation or final submission. Broader restart, source, data,
service or cluster rollback is deliberately unsupported. Known weak-check
success submits once. Exhausted known-failure attempts also submit once for
independent grading, matching upstream; neither path labels repair successful.

The original retry summary helper and prompt are reused, but their system/human
messages use the documented labelled text-helper envelope, not upstream role
transport. The full upstream driver, inference preflight, original initial/retry
prompt composition, kubectl rollback, metrics/traces and workload stack are not
ported. This is not full Stratus or full mode1. Actual pinned graph + real
Python process/broker/shared-ledger/runner tests exercise restore-before-retry,
summary refusal, unknown HTTP, restore refusal and exhausted failure, against
substitute Docker/provider components. No new paid call or actual Docker
acceptance is implied.

### mini-SRE expanded scoped catalog

The actual pinned mini-SRE run_stage can now select HTTP, declared graph service
status/logs/metrics/config/restart, source rebuild and data repair tools from an
operator-fixed native catalog. The exact catalog and schemas enter the complete
initial session, not an inferred eight-tool subset. Diagnosis remains read-only;
all tool calls still pass controller scope/schema policy. No bash or host shell
is executed. The prepared package passes its immutable tools.json explicitly.
The actual loop + gateway/broker/shared-ledger/fresh-attempt runner verifies HTTP
and scoped service config repair with independent grading, plus out-of-scope
service refusal without another inference. These tests use substitute app and
provider components, not real-model competence or Docker acceptance.

Mini-SRE also has an explicit `--observe` package workflow. It reuses the pinned
OracleResult class and existing bounded status/HTTP weak observers before the
first inference and before final submit. Unknown evidence stops; known unhealthy
observations are not silently called healthy, and terminal submission still
requires the independent controller grader. Observations and value-free action
telemetry share the same controller channel, deadline and experiment allowance.
`--http-contract` is a fixed disclosed JSON file, not an arbitrary URL, grader or
model-controlled endpoint. `--service` selects one declared graph service. This
is not full upstream workload/Prometheus/Jaeger integration or automatic rollback.
The copied mini package's public CLI cases now include unknown billing STOP,
fresh stable repair, a preservation-damaging first attempt, real concurrent
read-only workload sampling with substituted Docker, and the observation workflow.

## Continuation: actual pinned Stratus driver orchestration

`korix_adapter.stratus_driver` now extracts and executes the exact hash-pinned
`mitigation_task_main` function, including its none/naive/validate branches,
and exact deterministic `perform_rollback` loop. This is not a second invented
retry loop. The full upstream imports are NOT executed: Docker observers,
controller-broker graph stages, actual summary helper, scoped journal and final
submission are explicit ports. Diagnosis-start, mitigation-start and already-done
states are explicit controller choices. Unknown evidence/refused billing or
rollback closes effects, overriding upstream submit-on-inconclusive and
catch-and-continue behavior. Callback token fields are unknown, not zero;
controller usage stays authoritative.

The optional offline package switch is `--validate-retry --actual-driver` with a
fixed HTTP contract and current visible-env-only mutation catalog. This reuses
actual driver code, but is not full driver completion: inference preflight,
full main CSV/trajectory behavior,
general graph/data/source rollback and Prometheus/Jaeger remain missing. No
Docker/model acceptance is implied. This continuation is not in the earlier
October30 21:50 Drive package.

## Claude Code supported-route investigation

Official Claude Code docs support organization gateways, including server-side
provider credentials and budget control. They do not support non-Claude models.
OpenRouter documents a native Anthropic Messages route for Claude Code and only
guarantees compatibility for its Anthropic first-party provider. An OpenRouter
key is therefore a documented candidate for actual Claude upstream; it is not
proof this user's key/model/provider or budget gateway works. Product hosting
has separate unmodified-client/end-user-auth/no-resale requirements, and
commercial restrictions need use-case review rather than a guessed prohibition.

`claude_launch` only prepares a fail-closed fixed MCP configuration and launch
plan. It does not execute Claude Code. Actual execution is held pending
production controller Anthropic passthrough pricing/receipt claim/settle
and Docker runtime acceptance. Operator-run first test is selected; broader hosted
deployment is not approved. No provider key or subscription token is put in the
plan. Direct upstream execution is refused so it cannot bypass the budget.
`--max-budget-usd` is a client estimate and may overshoot; it cannot replace
controller financial admission. Current sources read October30:
- https://code.claude.com/docs/en/legal-and-compliance
- https://code.claude.com/docs/en/llm-gateway
- https://code.claude.com/docs/en/llm-gateway-protocol
- https://code.claude.com/docs/en/authentication
- https://code.claude.com/docs/en/cli-reference
- https://www.anthropic.com/legal/commercial-terms
- https://openrouter.ai/docs/cookbook/coding-agents/claude-code-integration
- https://openrouter.ai/docs/api/api-reference/anthropic-messages/create-a-message

The continuation also adds an unwired `internal/anthropicgateway` financial
boundary with injected transport/receipt ports, not a network proxy. It reserves
against the same experiment ledger before forwarding exact raw bytes, withholds
client output until confirmed matching generation/model/provider cost settlement,
and stops the whole ledger on any ambiguous response, receipt or cancellation.
Wrong model, duplicate/trailing JSON and exhausted allowance refuse before any
forward. This is offline groundwork. The caller's worst-case pricing/token bound,
real raw HTTP/SSE/header transport, generation-ID provenance and provider receipt
lookup still need implementation/verification before execution can be enabled.

Actual pinned `run_stratus_preflight` and its original tool-call validation are
now available through an explicit injected inference port; local tests cover its
two calls, first-call refusal and wrong echo args. This is NOT production
preflight wiring: the common broker currently fixes its application tool schemas
and cannot yet carry the probe-specific echo schema. No free/unaccounted probe
is silently executed during import or package preparation. Source provenance is
validated before any observation or inference. Trajectory summaries now count
actual graph events without exporting raw task/tool/secret content. Reused
rollback logs receive opaque accepted-change labels, not environment values.

The explicit `llm.native_envelope: full-client` transport now preserves the
actual mitigation driver's leading system/user message pair and subsequent
complete assistant/tool pairs, including retry stages. The legacy envelope
still rejects system messages. Docker-native prompt content is an explicit
port, not the original Kubernetes prompts. This covers message roles only,
not full diagnosis/main/provider compatibility. Offline native broker and
copied-package CLI tests check the roles before the scripted provider replies.

## Test allowances versus operator product runs

A financial grant for a developer's test is not a global product default.
Each operator run needs its own declared policy and separate durable accounting
identity. Do not inherit a previous test's USD/call/token allowance, multiply it
by retry count, or treat upstream tool-step limits as a spending grant.

The source Stratus profile is20diagnosis tool steps,20mitigation tool steps per
attempt,10mitigation attempts with `validate`, and the outer1800s agent deadline.
The shared backend does not set a uniform output-token limit when unspecified.
These are different controls: tool steps, model requests, per-output tokens,
input context, retry count, wallclock, and authorized cost are not interchangeable.
Helper summaries/reflections/preflight also consume model calls and accounting.

Local constraints still differ from upstream: native full-client history remains
128KiB; tool output remains16KiB; current scenario validation caps200model calls,
8192output tokens for Stratus/vendor profiles and5USD per run. These constraints
are not advertised as upstream limits. The old32-message history bound is raised
only for explicit full-client envelopes, to accommodate complete20step stages
without truncation. Legacy history rules remain unchanged. Further product policy
work must replace test-specific validators with an explicit per-owner policy,
verified model context/output limits and independently approved financial bounds.
No unlimited provider spending or selected user-facing product defaults are
implied by removing a test restriction.

## Actual official Claude runtime evidence

The standalone `agents/client-probes/claude_offline_runtime.py` checks unmodified
Linux x64 Claude Code2.1.314, official executable SHA256
`4487042b4c4f5d88d4568f68ae98aae0b1ffae58864cf57fb868641bc5f84594`.
The official binary is not copied into this source package. It must be obtained
separately under Anthropic's applicable terms. The probe requires Linux bubblewrap
network isolation and refuses external interfaces/routes. It mounts only runtime
libraries, adapter code and the verified executable, with a fresh temporary home,
no real credentials and no host settings. It disables nonessential traffic,
telemetry, error reporting and updates. A local scripted SSE provider drives the
actual CLI through Korix MCP's `submit` and a private controller Unix socket.
Only the declared MCP tool is exposed; built-in tools are empty. This establishes
runtime/flag/MCP compatibility, not a real model repair, Docker acceptance or paid
provider accounting. The CLI's own list-price estimate is not a billed receipt.

The normal `claude_launch.execute` remains fail-closed until the production raw
Messages accounting and supported provider receipt route are implemented and
verified. Local runtime evidence must not be used to enable direct paid bypass.

`internal/runpolicy` now validates separate developer-test and operator-run
identities/owners/allowances without a tiny inherited USD default, and verifies
explicit model context/output/reply bounds. It is NOT wired into production
scenario validation or launch. Existing financial ceilings have not been removed
or raised. This is internal policy groundwork, not completed multi-user billing.

The actual driver port now also executes pinned
`diagnosis_with_localization_task_main`, preserving its config/prompt construction,
source statistics and graph state/events through explicit Docker ports. Source
callback token totals remain unknown (`null`) when only controller accounting is
authoritative. Both diagnosis and mitigation preserve system/user roles with the
full-client transport; the old legacy envelope remains explicit text flattening.

`internal/anthropicgateway.NewHTTP` is a deny-by-default, injected Messages HTTP
handler. It checks an ephemeral bearer, exact route and bounded original JSON,
refuses unreviewed beta/version headers and body rewriting, and buffers native
JSON/SSE bytes until confirmed settlement. It has no network listener, upstream
provider transport, production pricing admission or live receipt implementation.
Unsupported count-token/beta routes fail closed. This remains offline groundwork,
not the production Claude route and not authorization to run a paid client.

The optional Go `TestOfficialClaudeRuntimeWithInjectedAccounting` now launches
its own compiled test inside the clean isolated network, starts the actual pinned
CLI via the MCP probe and sends its complete raw Messages requests through the
injected financial boundary. Each scripted request reserves first and receives
a unique synthetic generation receipt before SSE tool output is released. The
test confirms2requests/2settlements and exact remaining aggregate calls/tokens.
This is controlled synthetic billing, not evidence of any real provider receipt.

Actual CLI transport inspection showed `?beta=true` and a version-specific beta
header, so an explicit `HTTPPolicy` can now pin those exact native metadata values.
The values reach the injected forwarding context unchanged. Default no-beta policy
still refuses them; fixture acceptance does not establish upstream support. No
HTTP proxy may silently drop that metadata or translate native request context.
Real provider support, price admission and receipt provenance remain unresolved.

The optional official-runtime accounting test now uses the real Korix
`gateway.Server` and its shared experiment ledger over a private Unix stream,
not a fake tool-accepting controller. It covers submission, a scripted visible-env
repair on an in-memory application simulator, unknown receipt and insufficient
budget. Independent simulated state is checked after submission. The negative
cases prove no controller submission/effect when accounting is refused. The
simulator is NOT Docker, a real incident oracle or a real model repair.

Accounting errors now return a terminal client refusal instead of retryable502.
Observed official CLI retries/fallbacks after a502 could otherwise delay STOP.
The boundary already blocked further forwarding, but the client must also finish
with a clear failure. Unknown settlement closes the whole aggregate allowance;
insufficient allowance refuses before any scripted forward. Client attempts to
change beta headers remain refused by the exact native transport policy.

Private trajectory export now reuses pinned `save_combined_trajectory`, preserving
actual graph event messages and matching tool-call/result IDs in a fresh0700
controller-selected directory with0600file. The driver can explicitly capture
all diagnosis/mitigation events and export via `--private-trajectory-dir` plus an
opaque `--run-id`. Raw messages are private, not public result data or a shareable
artifact. Partial/error serialization is refused. This is trajectory export,
not complete source main/CSV/accounting lifecycle parity. The default remains
value-free public event counts; no private export happens without selection.

Official live OpenAPI correction: `MessagesResult` (nonstream) defines optional
`usage.cost`, `cost_details`, `is_byok` and response `provider`. Native docs examples
omit cost, so their omission is not proof the field is unsupported. Streaming
`MessagesDeltaEvent` does not document cost in usage. The isolated `NativeReceipt`
parser covers only nonstream direct native msg_* receipts with present USD/provider
and complete input/output/cache counters, rejecting unknown server-tool/iteration
usage. It is NOT wired to the gen-* boundary or an SSE provider. No native msg_*
ID is fabricated into a generation lookup ID. These facts come from the live
https://openrouter.ai/openapi.json schema, not a paid experiment.

Header provenance is now documented: official response-caching docs cover native
Messages and state `X-Generation-Id` exists on every response, including non-cache
responses; router-metadata docs identify that header for generation lookup.
`GenerationIdentity` rejects missing/duplicate/msg_*headers. An unwired strict
GETgeneration receipt parser checks matchingID/model/Anthropic, noncancelled,
nonBYOK, completeUSD, supported finish and text-only usage. Token inclusion across
cache/reasoning counters still needs route validation; retain full reserved tokens
rather than release them based on this parser's base native counters. Sources:
https://openrouter.ai/docs/guides/features/response-caching
https://openrouter.ai/docs/guides/features/router-metadata
https://openrouter.ai/docs/api/api-reference/generations/get-request-&-usage-metadata-for-a-generation

Private trajectory export can additionally write a source-shaped client-statistics
CSV with diagnosis and aligned mitigation/rollback rows. Unknown callback tokens
remain blank, not invented zero; detached summary usage is explicitly excluded.
It is private client telemetry, not billed usage or complete source-main parity.

Trusted request admission now has an explicit text-only maximum-pricing policy:
reviewed model/context/output, maximum input/cachewrite/output rates, full-context
reservation, maxoutput including supported manual thinking. Unsupported special
media/server tools/fast-tier/unknown priced fields refuse. Runtime fixtures use
synthetic rates. No operator's actual price/access/approval is inferred, and no
network provider transport is enabled by this policy. Cache/thinking sources read:
https://docs.anthropic.com/en/docs/build-with-claude/prompt-caching
https://platform.claude.com/docs/en/build-with-claude/extended-thinking

An injected `NativeTransport` now preserves exact request body/beta/version/query
and reads the documented `X-Generation-Id`, then retrieves the fixed HTTPS
OpenRouter generation receipt with controller-only bearer. It takes an injected
single-transaction RoundTripper, never creates a default network client or follows
redirects, rejects missing/ambiguous identity/non200/incomplete bodies, and retains
full reserved tokens through boundary-context `Reconcile` pending counter-inclusion proof.
Offline transport doubles verify body/header/identity/receipt matching. It is not
wired into launcher/provider execution, does not claim current model access, and
has not made any real provider request. Admission still requires independently
reviewed route rates and model context; no credentials are stored in artifacts.

Explicit product-policy separation (no actual allowance has been created):
- Absent/developer-test approval scope preserves the existing first-run .05USD,
  10request,4096reply contract and legacy scenario ceilings.
- `operator-run` approval scope requires an owner(project), stable approval ID,
  exact profile digest, reviewed model context/max output, explicit totalUSD,
  request/reply/aggregate tokens, steps and deadline. Match checks the owner and
  exact profile steps/deadline before credential preflight or claiming.
- Scenario operator-run scope accepts explicitly configured USD/request/reply
  limits rather than inheriting the old global5USD/200requests/8192reply ceilings.
  This does not select a default allowance, make spend unlimited, prove model
  support/prices, or change the frozen developer test approval.
- Claim-before-effects, persisted aggregate ledger, unknown-outcome STOP and
  independent credential exposure policy remain. Reuse of scope/ID/config is
  not renewed spending authority. User authentication/approval must be supplied
  by the operator execution context; these config records do not create it.
- Full-client message-size limits, supported client controls,1800s mapped-client
  timeout and10M aggregate token schema resource bound remain separate technical
  bounds. A larger configured model output can still hit client/protocol limits;
  operator policy acceptance is not proof of complete runtime compatibility.

Optional numeric Docker metrics are now part of actual driver weak observations
only when explicit public thresholds are provided. This adds no automatic
threshold, hidden grader access or Prometheus/Jaeger compatibility.

Experimental `SourceRollback` is an unintegrated primitive for explicitly declared
small editable source candidates, exact pre/postread and LIFO undo through existing
read_source/write_source tools. Controller output bound must be supplied from the
trusted runtime. Refuses drift/truncation/unknown effects; rebuild is explicit and
not an image rollback or repaired-app verdict. It now has an explicit source-only actual-driver option, verified with fixture
controller effects; it is now packaged offline with explicit scope/output-bound files, but not real-Docker accepted and is NOT
a general rollback solution. Mixed source/env catalogs refuse. After all LIFO
undos, a single fixed app rebuild must be confirmed before reflection/retry.
Private originals stay in memory.

Product default decision,2026-10-30: Stratus is the user's selected intended
Korix default once its integration is complete. ClaudeCode/Codex/other clients
remain explicit alternatives. Model/provider selection is independent. A
preparation-only runpolicy selector records this choice but marks incomplete
integrations unavailable for launch. The current scenario still needs an explicit
prepared agent entrypoint; there is no automatic native-reference fallback or
claim that selecting Stratus makes the unfinished integration ready.

Exact source `wait_for_stage_switch` is now reused with an injected controller
stage observer and bounded timeout. Optional driver stage coordination waits from
setup, then after diagnosis waits for mitigation/done. A diagnosis-only done state
skips mutation/repair submission. Unknown observer state STOPs. Tests use fixture
controller stages only; no production controller status transport or fullsource
main lifecycle is claimed. Task/model text cannot supply a stage observer.
Source-only rollback completion now requires confirmed rebuild after each dirty
edit, and after undo before retry. Edits at/above the16KiB exact-readback bound
refuse before changing source. Candidate-file state is not running-app state.

Capability preflight is now wired through fixed controller `llm` preflight modes:
text and tool. The broker constructs exact source-compatible prompts and a fixed
preflight_echo schema internally; the agent cannot supply arbitrary schemas. Both
calls use the normal shared ledger reserve/settle and call/deadline bounds. Exact
source preflight validates the echo before diagnosis. Actual-driver optional CLI
and offlinepackage option included. Fixture gateway/broker/source-driver tests
verify bothcalls charge and refusal stops before repair. Realprovider/Docker
acceptance remains required; no probe was run with an actualkey or model.

NativeClaude runnable-wiring slice:
- Explicit operator scenario nativeMessages model/context/cacheprice/metadata plus
  full-client envelope selects broker nativeMessages path. No default enablement.
- Supervisor rawloopback Messages bridge carries original JSON/metadata through
  private controller llm envelope. Go controller owns key/admission/sharedledger,
  fixedHTTPSMessages/generationreceipt. No OpenAI format rewrite.
- `claude_package` builds an offline imagecontext from operator-provided pinned
  official executable and immutable compatible Pythonbase. Vendorbinary is NOT
  included in the Korix handoff; applicable vendor distribution terms remain.
- OfficialCLI entrypoint recomputes pinnedlaunch plan, clean home/settings, strict
  MCP/declaredtools, telemetry/autoupdate off; no subscriptioncredentials.
- NativeMCP submit is localuntil cleanclientexit and allfinalmessages settled,
  then one controllerterminalsubmit. This prevents closing the accounting pipe
  before Claude's final response. Abnormalexit/refusal never terminalsubmits.
- Actualofficial2.1.314 isolatednetwork probe now verifies newlywired supervisor,
  launch, rawHTTPbridge and privatecontrollerpipe using localscriptedresponses.
  Separate Go broker tests verify nativeenvelope/sharedledger/receipt. NoDocker
  or paidprovider validation. Fullcombinedacceptance stillpending.
- Privateprotocol bounds currently128KiB envelope/response; oversizedcontext or
  completeoutput refuses without truncating or pretending fullfeature support.
Controller adds a fixed OpenRouter provider-routing object to the native request:
Anthropic-only/no fallbacks, require_parameters, data_collection deny and reviewed
prompt/completion maximum prices/request0. Original native messages/tools are not
rewritten, but top-levelJSON may be reserialized for that controller-owned field.
Cache-write/context rates must still be independently reviewed and conserved in
reservation; provider-specific max-price modifier semantics need user acceptance.

23:25 nativeintegration gate: actualofficialCLI now runs through configured Go
broker/gateway/privatepipe, not just isolated HTTP gateway. Isolatednetwork tests
cover terminalsubmit, simulatedenvrepair, unknownreceiptSTOP and insufficient
allowancebeforeforward under race. Providerreceipt/rates remain synthetic, no
Docker or externalinference. Supervisor latches any nativecontroller refusal and
requires no in-flight calls before the single deferredterminalsubmit.
Controller lifecycle now exposes a stage-only benchmark_status tool; actualdriver
CLI/package --controller-lifecycle uses it. No fault/grader result is exposed.
Mixed visible-env/smallsource changes now share oneglobalLIFOjournal, with exact
readbacks and fulljournalSTOP on unknown. Source undo requires confirmed rebuild.
This is still not general graph/data/image rollback or full telemetry support.
23:28telemetry controller slice: explicit scenario.agent.telemetry routes select
allowed run-owned graph services only. get_metrics/get_traces/get_services/
get_operations/get_dependency_graph now route to their Prometheus/Jaeger native
read APIs using existing bounded serviceHTTP backend. No callerURL, externalhost,
credential, shell or hidden evaluator. Every read consumes a controller step.
Queries/lookback/results are bounded; non200/truncated/nonJSON refuse. Declared
telemetry services and app instrumentation must be supplied by the operator.
No automatic telemetry sidecars, instrumentation, historical data or upstreamMCP
compatibility are claimed. Native Stratusgraph accepts these fixed catalog tools
in diagnosis/repair. Source wrapper semantics beyond those explicit ports remain
unverified. This is new capability wiring, not proof full Stratus is complete.
