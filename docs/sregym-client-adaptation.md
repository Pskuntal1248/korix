# SREGym client adaptation review

Review source: SREGym mirror pinned at `ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d`. This is a targeted implementation/dependency review, not a claim every line or transitive dependency has been audited.

Observed upstream repository: https://github.com/SREGym/SREGym
Observed client index: https://github.com/SREGym/SREGym/tree/main/clients

All 15 requested families remain in scope. No Kubernetes is an architecture constraint, not a functional scope reduction. A generic command container or this catalog alone does not implement these integrations.

| Family | Inspected source / dependency | Docker-native work still required | Verified Korix status |
|---|---|---|---|
| autosubmit | 34-line requests polling/submission helper | Vendor/upstream conductor protocol is not exposed; native automatic submission remains explicitly negative control | Actual pinned upstream automatic_submit loop through explicit scoped-controller port, policy/step refusal and independently failed negative control verified; no upstream HTTP/Docker compatibility |
| claudecode | CLI wrapper + driver; Anthropic key or OAuth; stream/session usage | Anthropic Messages/provider bridge, scoped MCP tools, remove hosted network tools, pinned CLI. Vendor executable use remains separate from MIT wrapper reuse | Exact MIT wrapper/driver bundled/hash-verified; actual deduplicated usage parser adapted via in-memory port. Documented Messages/SSE common-broker facade passes local protocol-fixture fresh-retry and unknown-billing STOP; NOT actual Claude CLI compatibility. No vendor protocol execution |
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
| stratus | LangGraph diagnosis/mitigation/rollback, weak oracles, Prometheus/Jaeger/kubectl tools, two inference preflight calls | Port graph semantics onto scoped Docker tools; actual telemetry stack; rollback contract; broker every inference including summarizers/probes | Actual hash-pinned BaseAgent/State/StratusToolNode graph scoped port with real LangGraph, broker/shared budget/runner and public finite CLI diagnosis/observations/crash tests pass race against substitutes. Offline source+38 hash-locked wheels context, clean offline interpreter and packaged seven-variant CLI verified; no live image. Full driver, preflight, telemetry, weak oracles and rollback missing; native reference loop still not Stratus |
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
recipes fit the finite public retry CLI. Other graph/data/source recipe contracts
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
