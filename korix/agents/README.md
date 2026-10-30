# External agent adapters

Status: development, not a supported-vendor compatibility claim.

Korix currently runs command agents in a restricted Docker container over a private JSON-lines stdin/stdout pipe. The separate HTTP host abstraction is not the production command-agent route. No Docker socket, provider key, hidden check definitions or reference diagnosis is passed to the agent.

`korix_adapter` adds an MCP stdio server over separately inherited controller pipes. It supports initialization/version negotiation, ping, tools/list and tools/call. The controller supplies the allowed tool catalog. The existing gateway independently authorizes every request; catalog visibility is not an authorization boundary. The adapter does not advertise the `llm` transport as an application tool.

The controller now writes `mcp-tools-private.json` from the same schemas used by its native broker when every declared application tool is supported. `llm` is excluded; unsupported tools do not silently become MCP-compatible.

Verified locally: Python unit tests, a real subprocess round-trip with separate MCP/controller pipes, and client -> MCP -> local supervisor -> controller round-trip with client stdout kept off the controller channel. A cross-language test reaches the actual Go gateway/shared ledger through the Python client/MCP/supervisor chain, repairs a fake application and confirms exhausted shared steps prevent mutation/submission. Supervisor termination also ends the child process group. This does not prove compatibility with any vendor client, runtime sandbox enforcement, a provider protocol bridge, or repair success.

Run the nonpaid tests:

```
cd agents
python3 -m unittest -v test_adapter
```

Missing before a vendor adapter can be enabled:

- Controller-side provider bridge for each client's actual API protocol, under the same aggregate budget. OpenAI Responses, Anthropic Messages and Chat Completions are not interchangeable.
- A pinned client binary and offline dependency image. No automatic live install during a scored attempt.
- Production packaging/wiring of the new container-local supervisor. It serializes local MCP subprocesses through the private controller pipe, isolates client stdout, bounds sessions and kills the client process group on deadline/exit. Separate-process local tests pass; no real vendor or Docker test.
- Runtime isolation, provider-side hosted tools and egress checks. CLI flags are not a security boundary.
- Explicit account/credential and spending approval for real runs. A local configuration file is not user consent.
- Independent lifecycle, preservation, stable repair and complete evidence tests with actual Docker and the real client.

## MCP references

- https://modelcontextprotocol.io/specification/2025-06-18/basic/lifecycle
- https://modelcontextprotocol.io/specification/2025-06-18/server/tools

The adapter has no generic proxy, shell executor, evaluator endpoint or baseline reset tool. App outputs stay untrusted data. Tool results are never treated as instructions to change routes or disclose credentials.

## Packaging contract

`adapter-image/Dockerfile` is a reference transport image only, built with the
`agents` directory as its context. It is not a ready vendor-agent image. An
operator-prepared derived image must contain the exact reviewed client binary,
its offline dependencies and controller tool catalog at a fixed path. The base
image and resulting image ID must be pinned for repeated scored experiments.
No live package install belongs in an attempt.

`TMPDIR=/work` is required for the private supervisor socket/client state under
Korix's read-only agent root. `/work` is the existing bounded noexec tmpfs. Client
binaries therefore belong in the immutable image, not downloaded into `/work`.
Clients which need executable writable caches require a separately reviewed
sandbox design, not removal of noexec. The runtime passes no model key or broad
network route. The strict optional local Chat Completions transport below is available; vendor protocol coverage remains missing.

This Dockerfile has been source-reviewed only. It has not been built or run
against Docker in this batch. Local subprocess tests do not prove its sandbox.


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


## Native scripted and automatic negative controls

`python3 -m korix_adapter.control --catalog /fixed/tools.json --script /fixed/actions.json`
executes a maximum of 64 explicit native controller actions from immutable
operator-prepared inputs. Each action is `{ "tool": "get_env", "args": {} }`;
arguments must be strings. The final action must be one empty `submit`. Generic
shell/files, model transport and arbitrary endpoints are excluded. The gateway
still authorizes and charges every action. Refusal stops the script immediately.
Tool output never chooses a next action or changes the route.

`--autosubmit-negative` replaces `--script`: it records `unknown/unknown` when
diagnosis is in the catalog, then submits without fixing anything. This is an
explicit negative control, not successful repair. An accepted submit requests
independent grading; the control prints `repair_passed: null`, never a verdict.
Diagnosis gating can still refuse a control that does not satisfy the declared
workflow. These are Docker-native equivalents for the narrow autosubmit/demo
control use cases, not direct upstream API/syntax compatibility or autonomous
agent implementations. Interactive file-trigger UI is not implemented.

Verified without paid calls or Docker: real Python supervisor/control processes
through the Go gateway/shared allowance; exhausted steps stop before mutation.
A full actual runner/StreamHost experiment independently fails the no-repair
negative attempt, then grades a scripted fake-app repair in a fresh attempt.
This does not validate production container packaging or any vendor client.


## Dependency-free native reference loop

`python3 -m korix_adapter.native --catalog /fixed/tools.json --max-steps 64 --max-seconds 300`
is a small real tool-driven agent loop, not a renamed third-party client. It
uses `KORIX_TASK` unchanged, calls only controller `llm`, validates one native
call, then executes that call through the same private gateway. No provider
credentials, arbitrary endpoint, shell or independent evaluator is available.
The controller budget/deadline remains authoritative. Model/action refusal,
malformed or repeated calls, local deadline and step exhaustion stop immediately
without invisible retries or automatic repair submission.

History keeps the full task and accepted diagnosis pair, plus recent complete
call/result pairs within the native broker's size/message bounds. It evicts only
whole old observation pairs, never rewrites the task, invents a summary, or
splits a call from its result. Eviction count is reported. Oversized individual
results refuse rather than silently truncate evidence. Submission reports an
unknown verdict until independent controller grading.

Tests run the actual Python loop/supervisor with the Go broker/gateway and fake
HTTP provider. A full runner experiment independently fails the first submitted
broken fake application, then passes a fresh model-driven repair attempt under
one persisted three-call allowance. There is no actual provider inference or
Docker in these tests, and this does not implement mini-sre/Stratus/vendor CLI
compatibility. The existing LangGraph reference remains separate.

## Actual pinned Codex client probe

Optional `client-probes/codex_mcp_probe.py` requires an externally prepared
absolute `KORIX_CODEX_BINARY` for exact `codex-cli 0.166.0`. It does not install
anything or use a saved account. It creates an empty private HOME/CODEX_HOME,
uses read-only client sandbox, disables shell/web/apps/plugins/multi-agent,
and directs Responses exclusively to a local fake SSE endpoint. That endpoint
requests a scoped MCP submit, then returns fixed text. No actual model or money.

Verified here with the official npm package installed with scripts disabled:
real Codex -> local fake Responses -> real MCP adapter/supervisor -> actual Go
gateway/shared ledger. Submit consumes exactly one step. Reproduce separately:

```
KORIX_CODEX_BINARY=/absolute/path/to/codex go test ./internal/gateway -run TestPinnedCodexMCPActualGateway -count=1 -v
```

Without that explicit variable the optional test skips, not passes as acceptance.
A second optional actual-client test performs set_env then submit against the
actual runner and simulated HTTP app. Healthy baseline, manifested config fault,
repair and teardown are independently verified; exactly two ledger steps are
charged. The fake endpoint chooses the repair, so this is client execution and
independent-grading proof, not autonomous model diagnosis. Run
`go test ./internal/agenthost -run TestPinnedCodex -count=1 -v` with the same variable.

This does not prove Docker isolation, real application repair, model billing, or a production
Responses bridge. Codex still advertises builtin resource/user-input tools in
this configuration; the capture is evidence of that remaining containment gap,
not permission to expose them. The tiny fake endpoint is test-only.
`client-probes/codex-0.166.0-protocol.json` retains structural request evidence
without prompts, paths, metadata values or credentials. Namespace-wrapped MCP,
streamed Responses, developer input and client metadata differ from the current
strict Chat Completions bridge. No binary is redistributed in this source batch.

Official package: https://registry.npmjs.org/@openai/codex/-/codex-0.166.0.tgz
License verified: https://raw.githubusercontent.com/openai/codex/rust-v0.166.0/LICENSE
Schema: https://raw.githubusercontent.com/openai/codex/rust-v0.166.0/codex-rs/core/config.schema.json

## Actual pinned OpenCode client probe

Optional `client-probes/opencode_mcp_probe.py` requires the exact reviewed
OpenCode 1.19.5 binary via absolute `KORIX_OPENCODE_BINARY`. No install or saved
account is used. Empty HOME/XDG config/data/cache, pure mode, explicit local
provider, disabled update/share/model-list fetch, and default-deny tools and
permissions leave only `korix_submit` enabled. Local fake Chat Completions SSE
selects that MCP tool. Actual CLI/MCP/supervisor/Go gateway/shared-ledger test
passed under race, charging exactly one tool step. It skips without the variable:

```
KORIX_OPENCODE_BINARY=/absolute/path/to/opencode go test ./internal/gateway -run TestPinnedOpenCode -count=1 -v
```

Observed important extra inference: OpenCode automatically made a title request
without tools before the two agent requests. Source review plus actual client
recheck verified `--title korix-fixed-test` prevents that helper call (two rather
than three local requests); optional test covers both modes. A production
launcher should set a controller-owned opaque title, not silently omit billing
for a helper that ran. Source: https://raw.githubusercontent.com/anomalyco/opencode/v1.19.5/packages/opencode/src/session/prompt.ts
This cannot be discarded or called
free in production. The existing strict bridge refuses streaming, max_tokens,
stream_options, system messages and schema differences. Production integration
must account for title/helper inference and preserve its scope under the shared
budget before enabling this client. Client output reported zero tokens/cost when
the fake SSE omitted usage; those client zeros are NOT billing evidence. No
binary is redistributed, real model call, Docker sandbox or repair claim made.
Structural capture: `client-probes/opencode-1.19.5-protocol.json`.

Official package: https://registry.npmjs.org/opencode-ai/-/opencode-ai-1.19.5.tgz
License verified: https://raw.githubusercontent.com/anomalyco/opencode/v1.19.5/LICENSE
Schema observed: https://opencode.ai/config.json

The finite stateless CLI also has an optional actual OpenCode repair test,
`KORIX_OPENCODE_BINARY=/absolute/path/to/opencode go test ./cmd/korix -run
TestStatelessCLIActualOpenCodeClient -count=1 -v`. Local fake SSE selects
set_env then submit; concrete Docker backend receives doubled Docker responses
and independent HTTP checks verify the simulated app. The test fixture cleans
the entire local client process group, mirroring required container cleanup.
This is not production client launch or live Docker/model evidence.

Both actual-client finite CLI tests now cover failed first submission followed
by a repaired fresh second attempt under the same persisted experiment ledger.
Fake provider replies deliberately control this sequence. It proves bounded
controller retry/client integration, not that either model discovered a repair.

## Explicit experimental OpenCode bridge

`korix_adapter.opencode_bridge.OpenCodeBridge` is a separate opt-in facade for
the observed pinned OpenCode1.19.5 Chat SSE shape. It requires exact controller
reply cap, model alias, MCP tool aliases/schemas and no helper/title request.
Initial client system text and task are preserved verbatim inside a labelled
native user envelope; no truncation or summary. Later history preserves whole
single tool-call/result pairs and rejects new task/system messages. Actual
model calls route through the existing native broker and shared ledger. SSE
is emitted only after complete broker validation/accounting, with no fabricated
usage. It is not streaming provider passthrough or full OpenCode compatibility.

The optional real-client test now reaches this facade, actual Go gateway and
budgeted broker with a fake provider, verifies two budgeted provider calls, actual MCP config mutation and real MCP
submit, then ends/waits the local client process group. It passes under race.
This is narrower than production Docker launch and does not verify account,
network isolation, model quality or real billing. `supervisor --opencode-catalog
FIXED_CATALOG --opencode-max-tokens EXACT_CONTROLLER_CAP` opts into this route;
it is mutually exclusive with --chat-catalog. A reviewed production launcher,
fixed title/config packaging and acceptance remain unfinished. The reply cap
must match the broker; it is not client-controlled spending authority.

`korix_adapter.opencode_client` now provides an explicit pinned 1.19.5 launch
path: fixed catalog aliases/default-deny permissions, isolated HOME/XDG state,
no saved account inheritance, local bridge only, fixed opaque title and pure
mode. Supervisor compares its explicit reply cap with controller-provided
`KORIX_MODEL_MAX_TOKENS` before starting anything. The Go agent host now passes
that non-secret cap from admitted LLM config. Cap mismatch refuses locally.
The actual-client/budgeted-broker test now uses this launcher and supervisor,
not the protocol probe's custom launch config. Mutation and submit pass race.
No container image with the client has yet been built/run, and live sandbox,
network enforcement and real provider/model repair acceptance remain missing.

The reusable launcher/bridge now also passes a real-client bounded experiment:
first real OpenCode submits without repair, independent runner grading fails;
a fresh second real OpenCode repairs and submits, independent HTTP grading
passes. Three fake-provider broker calls share the same persisted allowance;
new app/client/phase state is built per attempt and cleanup/evidence is checked.
The actual StreamHost, gateway, broker and runner are exercised. Docker and the
application/provider remain local substitutes. No autonomous/paid-model claim.

## Offline pinned OpenCode image context (not container acceptance)

`python3 -m korix_adapter.opencode_package --binary ABSOLUTE_REVIEWED_BINARY
--license ABSOLUTE_VENDOR_LICENSE --catalog FIXED_CATALOG --base
python@sha256:EXACT_LINUX_AMD64_DIGEST --max-tokens CONTROLLER_CAP
--destination NEW_CONTEXT` prepares only an atomic, hash-manifested build
context. It performs no install, build, image pull, sign-in or model call. It
requires the exact reviewed1.19.5 linux-x64-baseline binary SHA256 and vendor
MIT license hash, packages only adapter Python source, and fixes supervisor,
launcher, catalog and cap paths. The base must already be reviewed Python3,
glibc linux/amd64 and digest-pinned. The Alpine reference image cannot run this
glibc binary. Packaged MCP uses the current Python interpreter, not a guessed
`/usr/bin/python3` path. `python3 /opt/korix/launch.py` is the corresponding
command-agent entrypoint; Docker CMD alone does not bypass scenario validation.

The helper was exercised with the actual reviewed205MiB binary, vendor license
and public Python3.12-slim-bookworm amd64 registry manifest; all output file
hashes matched. This is NOT an image build/run or containment result. Build and
acceptance must use the normal hardened agent flags, with writable state only
on `/work`; do not relax isolation to make it pass. No packaged binary is
included in the source handoff. The offline binary-copy context exceeds the finite stateless CLI's8MiB/file
and32MiB/context bounds. Those bounds are unchanged. Alternatively,
`--build-download` in place of `--binary` prepares a small context (about64KiB)
with a fixed build-time installer. An explicit later Docker build will fetch
only the official pinned vendor tarball, verify its exact archive SHA256,
require exactly the two observed regular members, stream the selected binary
without generic archive extraction, verify size/binary SHA256, and install
mode0555. No vendor scripts run. The vendor archive helper was tested locally
against the actual public archive and produced the reviewed214386864byte
binary. Merely preparing the context does NOT fetch or run anything. The
small-context path fits the unchanged snapshot bounds, but a real hardened
Docker image build/run is still missing. The digest-pinned Python base must
also provide outbound TLS certificates for the explicit build download.
Archive source: https://registry.npmjs.org/opencode-linux-x64-baseline/-/opencode-linux-x64-baseline-1.19.5.tgz


The finite public CLI now has `TestStatelessCLIActualOpenCodeBudgetedBridge`:
actual reusable OpenCode/bridge traverses the run command, concrete Docker
backend with doubled Docker responses, real broker, durable allowance and
independent HTTP grading. Failed-first/repaired-second uses exactly three
provider calls with complete per-attempt usage. A missing-usage provider
response durably closes the allowance after one call; no second attempt or
rebuild/provider effect is allowed after restart with the same identity.
Both cases pass race. The provider and Docker runtime remain test doubles;
this does not prove model intelligence, live billing or container isolation.

Runtime path audit found and corrected image-specific issues that host process
tests could not prove: materialized inputs are mode0600, so image COPY now sets
module directories/files0555 and catalog/launcher/license0444 for nonroot;
`PYTHONPATH=/opt/korix` preserves imports from hardened `/work`; scrubbed client
TMPDIR stays inside private HOME instead of readonly `/tmp`.

Source/readback audit also found OpenCode1.19.5 starts a background npm plugin
dependency install even in pure mode. The launcher now sets npm offline,
ignore-scripts, disabled audit/fund and a fixed loopback-only registry, plus
disables project config/autocompact/FFF. This refuses runtime dependency
fetching, not a claim the client has no internal install machinery.
Official sources inspected:
https://raw.githubusercontent.com/anomalyco/opencode/v1.19.5/packages/opencode/src/config/config.ts
https://raw.githubusercontent.com/anomalyco/opencode/v1.19.5/packages/core/src/npm.ts
https://raw.githubusercontent.com/anomalyco/opencode/v1.19.5/packages/core/src/npm-config.ts
https://raw.githubusercontent.com/anomalyco/opencode/v1.19.5/packages/core/src/flag/flag.ts
An actual two-attempt client/broker experiment traced every descendant connect
syscall: seven IPv4 connects, all127.0.0.1; no external IPv4/IPv6 connect observed.
This is one traced local process test, not an egress guarantee.
Hardened Docker network-none remains mandatory and is not live-verified here.

## Actual pinned Gemini CLI probe

Optional `KORIX_GEMINI_BINARY=/absolute/path/to/gemini` tests require official
`@google/gemini-cli@0.66.0`, reviewed locally with install scripts disabled.
The package license is Apache2.0. No vendor code/binary is redistributed.
`go test ./internal/gateway -run TestPinnedGemini -count=1` exercises actual CLI,
local fake Gemini SSE, MCP/supervisor and actual gateway/shared tool-step ledger.
`go test ./cmd/korix -run TestStatelessCLIActualGemini -count=1` also exercises
failed-first/repaired-second finite CLI attempts with Docker response doubles
and independent simulated HTTP grading. Both pass race. Model calls in these
probe tests are FAKE SSE, not broker-accounted provider inference. Do not mistake
this for the stronger experimental budgeted OpenCode bridge.

Isolated HOME/user settings, fixed fake-local key/base URL, disabled telemetry,
updates/extensions and exact MCP aliases are used. In0.66.0 `tools.core: []`
denies MCP tools too. Only explicit `mcp_korix_*` aliases expose the intended
catalog; no builtin tool declarations were observed. Gemini adds a
`wait_for_previous` boolean to advertised MCP tool schemas. Its MCP environment
filter refuses PYTHONPATH, so a fixed Python command sets the reviewed adapter
path. User-owned temporary system-settings files are ignored for ownership,
so the probe uses its fresh isolated user settings without changing ownership
or disabling the check. These are client observations, not permissions to
weaken sandbox safeguards.

`client-probes/gemini-0.66.0-protocol.json` retains structure-only requests,
package-tree fingerprint, tool schemas and generation settings. Prompts/private
paths/headers/tool outputs omitted. Gemini systemInstruction already exceeds
the native initial-message bound; current native bridge does not accept this
protocol. Production Gemini mapping must preserve full context and generation
semantics while routing every inference/helper through aggregate accounting.
No live provider, billing, container containment or autonomous repair proof.
Official source package:
https://registry.npmjs.org/@google/gemini-cli/-/gemini-cli-0.66.0.tgz

Gemini sequencing compatibility is explicit: actual client preserves its added
`wait_for_previous` boolean in MCP call arguments. The unchanged generic MCP
route lets the controller refuse this undeclared argument. Optional
`korix_adapter --gemini-wait-argument` consumes only this exact boolean before
controller dispatch, refuses non-booleans and controller-schema collisions,
and keeps the already serialized controller pipe for both true and false.
It does not grant parallelism or change tool authorization. Actual-client tests
verify generic-route refusal and explicit-route acceptance. Client subprocess
groups are terminated and waited even after successful completion.

The actual reusable OpenCode/broker route also has a diagnosis-phase experiment:
`TestPinnedOpenCodeDiagnosisThenRepairIndependentlyGraded`. First provider
reply attempts an app mutation before diagnosis, which the controller refuses;
it then submits an incorrect exact diagnosis, repairs the simulated app and
submits. Independent grading separates successful HTTP repair from incorrect
diagnosis and does not pass the attempt. A fresh second actual client submits
the matching label, repairs and passes both independent checks. Seven fake
provider calls share one persisted allowance, with per-phase accounting and
one actual mutation per attempt. The expected label is absent from all model
requests until it is supplied as the second test-provider candidate. Diagnosis
receipt withholds correctness; previous candidate state does not reach the
fresh client. This proves routing, phase gating and exact authored-label
scoring, not semantic diagnosis quality. The underlying-runner test uses a local diagnosis-capable backend substitute.
The finite public CLI now separately supports single-app exact-label diagnosis
and has an actual-OpenCode/broker test over concrete Docker backend response
doubles. It fails the first repaired-but-wrong diagnosis and passes the fresh
second attempt with matching diagnosis and independent HTTP repair. Neither
test establishes real Docker containment or semantic diagnosis quality.

## Export the controller's exact catalog without running anything

`korix agent-catalog SCENARIO.yaml > tools.json` validates the scenario and
exports the same native schemas used by the broker, excluding `llm`. It does
not read credentials, contact Docker/providers, admit a runtime or grant
execution. Only declared tool names/schemas are exported, not app env values,
fault/check expectations or private diagnosis labels. The packaged-OpenCode
finite CLI integration test now uses this public command before preparing its
small context, rather than calling an internal schema helper directly.

## Exact upstream mini-sre loop, explicit scoped-command probe

`KORIX_MINI_SRE_SOURCE=/path/to/reviewed/SREGym go test ./internal/gateway
-run TestPinnedMiniSRE -count=1` runs the actual upstream `run_stage`, parser,
session and countdown logic from pinned source, with its imported local files
hash-checked before import. No upstream source is redistributed here; upstream
MIT and mini-swe-agent notices stay with that source checkout. Installed
requests/rich dependencies are used for import, not provider/account access.

This is an explicit semantic port: model replies still contain one bash block,
but only `korix-tool NAME JSON_OBJECT` is parsed and dispatched to the fixed
controller. No shell is executed. Backend is replaced with controller prompt
transport preserving full labelled session; LiteLLM retries/provider routes and
upstream network conductor are not used. A controller submission moves the
local stage to finished; no fake upstream submission receipt is manufactured.
Local hard cap8/no wrap-up calls are deliberate differences from upstream80/3.

Verified: actual upstream loop -> Python supervisor -> real Go gateway/broker
and persisted budget -> local fake text provider, inspect/change/submit.
A one-call allowance refuses the next inference, stops without upstream retry,
and leaves app unchanged. No Docker containment, upstream bash/conductor wire
compatibility, diagnosis-stage allocation or autonomous model-quality claim.


Mini-sre follow-through: a separate actual upstream-loop experiment test runs
failed-first/repaired-second independent HTTP grading with fresh upstream
session/backend/process state and the same three-call persisted allowance.
No previous observations enter the new attempt. Both lifecycle/cleanup records
are verified over local substitutes. A model reply containing an arbitrary
shell command is separately refused before any action dispatch; the scoped
port never invokes upstream `tools.run_command` or a shell.

The optional mini-sre scoped port also runs through the public finite experiment
CLI and concrete Docker backend with Docker response doubles. It verifies
failed-first/repaired-second, actual broker usage artifacts per attempt,
shared allowance, inspection totals (3calls45tokens) and refusal to reuse the
stable experiment identity. The process is substituted for Docker execution;
there is no mini-sre image packaging or live containment claim.

The pinned mini_sre scoped port also permits explicitly declared diagnosis,
logs and app_status calls (gateway policy remains authoritative). Public CLI
variants verify wrong diagnosis plus successful repair fails independently,
fresh correct diagnosis plus successful repair passes, and diagnosis/repair
phase accounting is recorded. Its status/logs variant checks observations reach
the next upstream session, with the seeded log credential removed, then records
6 model calls/90 tokens across fresh attempts. This remains a scoped-command
semantic port, not upstream shell/conductor compatibility or autonomous quality.

### Pinned upstream autosubmit negative-control probe

`KORIX_AUTOSUBMIT_SOURCE=/exact/reviewed/SREGym` optionally enables the actual
hash-verified `automatic_submit` loop. Its module-local HTTP object is replaced
with a scoped controller semantic port before invocation; no network request is
made. The original loop polls local state, maps diagnosis to explicit
`unknown/unknown` rather than the upstream placeholder `yes`, and requests
independent repair grading without mutation. Refusal stops rather than invoking
upstream's long network retry; local polls are bounded. Gateway tests cover
repair-only, diagnosis-then-submit, policy refusal and shared-step exhaustion
between diagnosis and repair submission. An actual runner independently fails
the negative control before a fresh scripted repair passes. No upstream HTTP
compatibility, autonomous repair, real Docker or packaged upstream source is
claimed. Upstream source and MIT license are checked, not redistributed.

### Offline mini_sre scoped-port package

`python3 -m korix_adapter.mini_package --source /reviewed/SREGym --wheels
/reviewed/wheels --catalog /fixed/tools.json --base python@sha256:... --destination
/new/context` prepares an atomic dedicated context, not an image. It verifies
all imported upstream source and license files, copies only that subset with
both notices, and checks nine exact pure-Python wheel hashes from
`korix_adapter/mini_dependencies.json`. Obtain the listed wheel files explicitly
from the recorded PyPI URLs. No dependency resolution or download runs in this
command. Later image build uses `--no-index --no-deps --require-hashes` only.
The image has a fixed supervisor/scoped entrypoint, private `/work` state and
non-root user. No provider key, upstream shell or conductor route is granted.
Base must supply Python3.12+ and pip. Source subset has no LiteLLM execution.

Verified: exact wheels installed offline in a clean local virtual environment,
`pip check` passes, generated source/adapter files run all four actual upstream
loop public-CLI variants (repair/diagnosis/observations/crash) using that clean
Python. Snapshot revalidation catches unexpected bytecode writes; packaged runs
set `PYTHONDONTWRITEBYTECODE` as the image does. Set `KORIX_MINI_WHEELS` and
optionally `KORIX_MINI_PYTHON` to enable those packaging checks. No actual image
build, runtime containment or production acceptance is claimed.

### Native-control offline package

`python3 -m korix_adapter.control_package --catalog /fixed/tools.json --base
python@sha256:... --destination /new/context --script /fixed/actions.json`
prepares the exact native-control supervisor context with no dependencies or
network installs. `--negative` replaces `--script` for the automatic negative
control. It validates the complete fixed script before creating the context;
no output chooses actions. The manifest labels controls as non-autonomous and
container acceptance as unverified. Do not use these as autonomous agent scores.

Actual generated package sources now run through the finite public CLI with
Docker response doubles: fixed repair succeeds on the first independent grade;
the negative control exhausts two fresh attempts without repair and exits1 as a
scored failure, not an infrastructure error. Both use zero provider calls.
This verifies the process/package contract, not a real image or containment.

### Native reference model-agent package

`python3 -m korix_adapter.native_package --catalog /fixed/tools.json --base
python@sha256:... --destination /new/context` prepares a dependency-free
supervisor/native-reference image context with fixed inner steps/time, private
state and non-root user. Model access remains through the actual controller
broker and shared allowance, not a provider key inside the agent. This is
Korix's reference loop, not mini_sre, Stratus or any vendor identity.

Generated package sources run four public finite-CLI variants against the local
fake provider and Docker doubles: repair retry, independently graded wrong then
correct diagnosis with repair, status/metrics/log observation flow, and pinned
process-crash/restart incident. Phase, usage, grade and fresh-attempt checks are
shared with the actual-client cases. Image build/run, autonomous quality and real
provider billing remain unverified. Context and manifests do not claim them.

## Interactive native demo controls (partial demo-family adaptation)

`python3 -m korix_adapter.demo --catalog /fixed/tools.json --script /fixed/actions.json --triggers /work/private-demo --max-seconds 60`
uses the same fixed native action script as the scripted control. A private owned
0700 trigger directory must exist and be fresh. An operator creates one empty
0600 `next`, `skip` or `quit` file for each waiting action. Quit has priority over
skip, then next. The total deadline is at most 300 seconds. Application output
cannot advance the script. A refused controller action stops immediately;
skipping the final submit does not invent submission or a passing verdict.
No shell text, kubectl, broad network route or evaluator tool is introduced.

Verified: unit tests for next/skip/quit/deadline/stale/symlink/malformed-trigger
refusal, plus real Python demo/supervisor processes through the actual Go gateway
and shared ledger for repair, skip, quit and budget exhaustion. Separate source
checks execute only the exact pinned upstream parser/stage helper functions in
isolation, with malicious expression parsing refused. Those helpers are not the
production interactive loop. The native loop is a semantic adaptation, not the
actual upstream driver, HTTP/MCP wire compatibility or autonomous repair proof.
Offline `korix_adapter.demo_package` now prepares an immutable-base context with fixed catalog/actions and a fresh private tmpfs trigger directory. The finite public CLI snapshots that context and runs its real interactive module against Docker responses, with independent grading and output evidence. A separate runner experiment independently fails the first negative attempt, then grades interactive repair in a fresh attempt. Test operators supply explicit next triggers. Live Docker interactive execution/containment remains unverified.

## Actual pinned Copilot CLI probe

Optional `client-probes/copilot_mcp_probe.py` requires absolute
`KORIX_COPILOT_BINARY` for exact GitHub Copilot CLI1.0.105 and verifies the native
binary SHA256 before execution. It uses private empty HOME/state, documented
`COPILOT_OFFLINE=true` and a local fake Chat Completions SSE provider. No GitHub
login, subscription, key or real inference. Built-in MCPs, custom instructions,
auto-update, telemetry, ask-user and bash-env are disabled. The model tool list
contains only `korix-<tool>` aliases; MCP approval is explicit `korix(tool)`.
No allow-all flag is used. Flags are not a runtime isolation boundary.

Verified under race: actual CLI/MCP/supervisor -> real Go gateway/shared ledger
submit; independent runner baseline/fault/repair/teardown; public finite CLI
failed-first/repaired-second simulated Docker run. Shared tool steps are charged;
local fake model requests are not presented as provider usage. The request shape
has temperature, top_p and penalty settings not honored by the current broker.
They must not be silently dropped: a production provider bridge remains missing.
No live Docker, real application, autonomous model or billing acceptance.

Reproduce with the prepared exact binary:

```
KORIX_COPILOT_BINARY=/absolute/path/to/copilot go test -race ./internal/gateway ./internal/agenthost -run TestPinnedCopilot -count=1
KORIX_COPILOT_BINARY=/absolute/path/to/copilot go test -race ./cmd/korix -run TestStatelessCLIActualCopilotClient -count=1
```

The official package license permits running copies and redistribution of
unmodified copies only within an application/service with material added
functionality, retained license/notices and independent application licensing.
It does not permit binary modification/adaptation. This source batch contains no
Copilot binary or modified vendor code. GitHub service access has separate terms;
none was used. Observed package/license sources:
https://registry.npmjs.org/@github/copilot/-/copilot-1.0.105.tgz
https://registry.npmjs.org/@github/copilot-linux-x64/-/copilot-linux-x64-1.0.105.tgz

## Actual pinned Stratus base graph scoped port

`python3 -m korix_adapter.stratus --catalog /fixed/tools.json --source /fixed/reviewed-sregym --max-steps 20`
loads exact hash-verified upstream `BaseAgent`, `State` and `StratusToolNode`
modules, with only module-local submission/tool/backend ports. The real LangGraph
call-model/tool/post-round/conditional graph runs. Model requests and scoped tool
effects reach the same controller broker/shared ledger; no key, shell or upstream
HTTP conductor is imported. Controller task text and complete tool-call/result
pairs are retained. History overflow refuses rather than truncating or inventing
a summary. The outer supervisor/controller deadline bounds graph execution.

Two deliberate differences: step-limit forced submission stops without another
inference or grading request; upstream rejection-pair filtering is disabled so
complete evidence remains in context. No full Stratus equivalence is claimed.
Diagnosis/repair phases use the controller's actual gate, not a private oracle.
Weak oracles, Prometheus/Jaeger, original driver, rollback stack, summaries and
two-inference preflight are not ported. An offline graph image context is now prepared and locally tested;
live Docker graph acceptance remains unverified. A graph must not be renamed full Stratus.

Verified: actual graph process with real broker/shared allowance and independent
runner failed-first/repaired-second grading; public finite CLI diagnosis,
logs/status/metrics, process-crash, durable unknown-billing STOP, stability and preservation variants against simulated Docker; isolated
process tests for accepted submit, exact pairing, refusal STOP and step-limit
no-submit. Fake provider responses choose actions, so none proves autonomous
model diagnosis/repair quality or real billing. Optional tests skip without exact
source and prepared dependency environment:

```
KORIX_STRATUS_PYTHON=/absolute/path/to/python KORIX_STRATUS_SOURCE=/reviewed/sregym go test -race ./internal/agenthost -run TestPinnedStratus -count=1
KORIX_STRATUS_PYTHON=/absolute/path/to/python KORIX_STRATUS_SOURCE=/reviewed/sregym go test -race ./cmd/korix -run TestStatelessCLIActualStratusGraph -count=1
```

Test environment used Python3.12.15, LangGraph1.2.18 and langchain-core1.7.0.
`client-probes/stratus-scoped-dependencies.txt` freezes actual installed versions,
and `stratus_wheels.json` pins all38 wheel filenames and SHA256 values. A clean Python3.12 environment installs those exact wheels offline, with hashes and dependency consistency checked. Runtime startup checks recorded versions against `stratus_dependencies.json`; neither version nor wheel matching replaces a transitive source/license audit.
SREGym's MIT notice remains required when distributing its source. Primary graph
package metadata names MIT; that does not imply every transitive package is MIT.


`python3 -m korix_adapter.stratus_package --source /reviewed/SREGym --wheels
/reviewed/wheels --catalog /fixed/tools.json --base python@sha256:... --destination
/new/context` prepares the graph-only linux/amd64 context. It copies only the
three reviewed upstream modules and main notice, checks every dependency wheel
before and after copy, and uses offline hash-required no-dependency installation
with a network-disabled build step. No sign-in, download or Docker call occurs
in preparation. The resulting image is not built or accepted here. Set
`KORIX_STRATUS_WHEELS` as well as the source and Python variables to exercise
packaged copied modules/catalog/source in all seven finite-CLI graph variants.
These tests use a clean offline-installed local interpreter, not image execution.
The wheel archives are not bundled in the source batch. The recorded filenames
and hashes are inputs, not permission to trust or redistribute their contents.

## Pinned Copilot controller-generation route

`korix_adapter.copilot_client` verifies the exact1.0.105 binary before its version
probe, creates private temporary account state, disables updates/telemetry and
built-in MCPs, and exposes only exact scoped Korix tools. No provider/account
credential is inherited. `copilot_bridge` maps the observed Chat SSE protocol
to the common controller broker and shared allowance. Complete context and
call/result pairs are preserved; unknown billing stops subsequent attempts.

This route explicitly overrides client sampling hints using controller-generation
mode. It is not native provider/sampling equivalence. No live Docker or provider
acceptance, subscription use or autonomous repair quality is claimed.

```
KORIX_COPILOT_BINARY=/absolute/reviewed/copilot go test -race ./internal/agenthost -run TestPinnedCopilotControllerBridge -count=1
KORIX_COPILOT_BINARY=/absolute/reviewed/copilot go test -race ./cmd/korix -run TestStatelessCLIActualCopilotBudgetedBridge -count=1
python3 -m korix_adapter.copilot_package --build-download --license-file adapter-image/COPILOT-LICENSE.md --catalog-file /fixed/tools.json --base python@sha256:... --cap 1024 --controller-generation --destination /new/context
```

The small context's explicit later build downloads one fixed, hash-checked
unmodified official archive and verifies its license and binary before install.
Preparation performs no download/build/login. The vendor binary is not bundled
in this source tree. Keep COPILOT-LICENSE.md with redistributed copies and review
its conditions. Service access has separate terms and authority.

## Pinned harness support

The harness family is support code, not an independent repair agent.
`korix_adapter.harness.Harness` verifies and loads actual upstream identity,
mitigation-stage and token helpers. Only explicit opaque controller identity is
accepted. The mitigation prompt names the scoped submit tool instead of an HTTP
conductor. Client usage stays separate from billing. Any unknown per-call count
keeps its aggregate total unknown; known subtotals are labelled separately,
cache/reasoning breakdowns are not added twice, and duplicate call IDs refuse.

`harness_package --source /reviewed/SREGym --destination /new/support` copies only
the exact three helpers and MIT notice atomically. No inference, installation,
account, model, network or image operation occurs. Tests verify actual imported
helpers, copied sources, tamper refusal and unknown/zero accounting semantics.

```
KORIX_HARNESS_SOURCE=/reviewed/SREGym python3 -m unittest test_harness -v
python3 -m korix_adapter.harness_package --source /reviewed/SREGym --destination /new/support
```

## Full-client context envelope and product budget profiles

`agent.llm.nativeEnvelope: full-client` explicitly enables64KiB initial content
and128KiB serialized history for clients whose original instructions exceed the
legacy16KiB/32KiB envelope. Other messages retain16KiB each. The exact provider
request, including tools/routing/escaping, must fit256KiB. Oversized input is
refused, never truncated. Dollar, token, call and time allowances do not grow.
Worst-case serialized input/schema/wrapper plus reply still reserves before any
provider request. These byte ceilings do not establish model context support.

`budget_profiles.plan` exposes distinct pinned SREGym family controls without
pretending there is one universal upstream allowance. It requires an explicit
aggregate dollar/call/token/step/time allowance and reviewed model context/reply
limits. It returns a nonexecuting plan, not permission to spend or mutate a run.
mini_sre's observed65536 reply cap is a product profile, not the small test cap;
Stratus has20 steps per graph and10 mitigation retries, Jev40 evaluation calls,
and Cloudthinker separate turn/resume/approval limits. All profile/helper/retry
inference must still consume the SAME approved aggregate allowance. No profile
automatically applies itself to scenarios or removes unknown-billing STOP.


### Licensed wrapper source for all fifteen families

The exact upstream MIT client wrappers are included in `upstream_sregym/`,
including Claude Code/Radar, Cursor, CloudThinker and TierZero. They are source
for adaptation, not runnable Korix integrations. Do not invoke their upstream
drivers: they retain native shell/network/cluster or hosted-account behavior.
No proprietary vendor executable is included in this source bundle.

From the repository root, verify the source without imports or external effects:

```sh
PYTHONPATH=agents python3 -m korix_adapter.wrapper_bundle
```

Gemini and Codex now have small fixed-archive vendor build contexts. Both
actual clients passed all five finite public-CLI substitute variants, including
unknown-billing STOP and fresh retry isolation. Fixed archive extraction has
been tested locally. Docker builds/provider inference are for separate runtime
acceptance. Codex installs only the main binary, not voice/code-mode helpers.
Both use explicit controller-generation bounds, not native sampling parity.
See `docs/sregym-client-adaptation.md` for the exact per-family proof boundary.

### Optional Stratus weak status preflight

The exact-source graph and offline graph packager now accept explicit
`--status-preflight`. This requires scoped `app_status` in the fixed catalog and
copies/verifies the pinned `OracleResult` source in packaged contexts. Missing,
refused or malformed observation stops before inference. Known unhealthy status
is expected in injected incidents and does not reject startup. This is a weak
Docker running/status observation only, not workload success, hidden grading,
full Stratus preflight, rollback or mitigation retry parity. The existing graph
still consumes the same controller allowance and uses independent submission.
The finite public-CLI logs case exercises this option with the actual pinned
graph and copied package; image execution remains separately unverified.

The Stratus graph now honors explicit controller `KORIX_NATIVE_ENVELOPE=full-client`
with64KiB initial content and128KiB serialized history, matching the controller's
opt-in byte envelope. Legacy16KiB/32KiB defaults remain. Complete messages/pairs
are retained or the request stops; no truncation, summarization or hidden calls.
Model context affordability, exact serialized provider request bounds and shared
allowance checks remain controller-owned and are not raised by this setting.

### Explicit pinned Stratus diagnosis-to-repair stages

The graph and packager accept `--staged`, requiring both scoped submissions.
Diagnosis uses a read-only allowlist plus `submit_diagnosis`; a model-requested
mutation is refused before dispatch. After controller acceptance, a fresh repair
graph receives the full original task and labelled authored diagnosis/receipt,
not hidden correctness. Both stages use the same channel and aggregate allowance.
Step exhaustion/refusal stops; no forced submit or automatic rollback is added.
The public-CLI diagnosis case exercises staged copied modules, failed-first and
repaired-second attempts, and shared accounting. This remains a scoped two-stage
port, not the complete upstream Stratus driver/retry/rollback/telemetry system.

### Numeric weak oracle companion and local CLI product controls

`stratus_oracle_mcp` exposes fixed no-argument `weak_status`/`weak_metrics` only.
Operator-fixed ceilings cover CPU percentage, memory bytes and process/thread
counts. Missing/malformed evidence is unknown, never zero/success. Optional
`companion_config --kind stratus-oracle --thresholds /fixed/ceilings.json` prepares
private stdio config; no process is launched. This is Docker numeric status, not
Prometheus/Jaeger, workload grading or rollback permission. A process/shared-step
fixture proves both weak observations can pass while independent business repair
fails; fresh retry remains independently graded.

Explicit `sregym-codex`, `sregym-copilot`, `sregym-geminicli`, `sregym-opencode`
profiles now map the controller's positive deadline up to1800s into both packaged
supervisor and CLI timeouts, requiring explicit steps/calls/reply/aggregate tokens.
Legacy300/290s remains. The controller's reply cap is passed exactly; these
profiles do not raise the default8192 reply ceiling or grant money, account
access, native sampling parity or hidden helper calls. All retries still use
the same approved aggregate allowance. Other unmapped families remain refused.

### Scoped visible-environment rollback companion

`rollback_mcp` journals up to20 accepted single-app `set_env` changes only after
exact readback of existing controller-visible non-secret values. Explicit LIFO
rollback first checks current value has not drifted, restores only that recorded
value, then verifies readback. Drift, refusal or unknown effect stops the journal
without automatic retry. History omits keys/values. `companion_config --kind
rollback` prepares private fixed stdio config, no process effects. Container
recreation can discard ephemeral files, as existing tool policy warns. This is
not source/data/network/image rollback or full Stratus rollback parity. Shared
step-budget process fixture confirms rollback can restore the incident state
without claiming repair, then a fresh attempt is independently graded.

`companion_package --source /reviewed/SREGym --destination /new/stack` packages
all four scoped companion endpoints atomically with exact pinned Jev/OracleResult
sources and MIT notice, module hashes and no vendor/model/Docker effects. It is
an offline input to a separately approved launcher, not evidence that a vendor
accepts those endpoints. Stratus graph results now include bounded value-free
local controller action durations/statuses; no arguments, outputs, task, keys or
private correctness is included. This is local action telemetry, not distributed
tracing, native upstream telemetry or bill reconciliation.

`companion_router` prepares one MCP endpoint combining fixed native tools with
explicitly selected namespaced Radar/oracle/journal and Jev endpoints. All use
one controller channel, and any refused/unconfirmed operation stops the combined
endpoint rather than falling back through another route. Its scripted process
fixture runs over the shared budget and independent retry grader. This provides
scoped endpoint wiring, not vendor model-schema/launcher compatibility: a vendor
bridge must separately review/accept the combined fixed schemas before use.

### Explicit scoped Stratus mode1 workflow

`python3 -m korix_adapter.stratus_package ... --workflow --thresholds
'{"cpu_percent":100}' --sustained-seconds 2` prepares an offline context with
fixed operator thresholds, exact pinned graph and weak-oracle source. Thresholds
are configuration, not hidden incident data or permission to run. The catalog
must include app_status, submit_diagnosis and submit, plus app_metrics for numeric
checks. This path takes known status/numeric preflight observations, runs a fresh
read-only diagnosis graph then a fresh repair graph, and takes bounded weak
postflight observations before forwarding terminal submit. It does not send tools
after submit closes the channel. Known injected-unhealthy preflight is expected;
unknown preflight stops before inference. Postflight never decides repair success.

All observations and model/tool calls share the original controller allowance.
No extra retry, reset, rollback, grading access or provider helper is enabled.
The result carries only weak verdicts, stage summaries and bounded value-free
local action timing. The controller still independently grades the app. Failure
or unknown is not silently converted to success. This is a scoped workflow port,
not upstream full-driver compatibility or distributed telemetry. An actual pinned
graph/copied-package/public-CLI fixture passes with failed-then-repaired fresh
attempts under a shared budget, fake Docker and scripted provider. Real Docker,
autonomous models, all client families and full SREGym parity remain unverified.

The scoped workflow also accepts one operator-fixed `--service` for a declared
application graph. It requires `service_status` and optional `service_metrics`,
never falls back to the primary app, and passes the same fixed service on every
observation. The gateway independently enforces allowedServices. This is not
service discovery or a model-selected scope. Invalid selectors or incomplete
catalogs fail before any observation or inference.

`TestLiveStratusFiniteExperimentCLI` is a separate opt-in real-Docker fixture:
`KORIX_RUN_LIVE_STRATUS=1`, exact `KORIX_STRATUS_SOURCE`, and offline
`KORIX_STRATUS_WHEELS` are required. It builds the workflow package, runs actual
pinned graph code with a local scripted provider, independently fails the first
unrepaired attempt and passes a fresh repaired attempt. It compiles here but
has not been executed on Docker. No real-model quality, paid billing or full
Stratus driver acceptance follows from its existence.

Jev's scoped evaluator and the combined companion endpoint can also be fixed to
one declared graph service with `--service`. The same fixed scope is used by
Jev status snapshots, Radar-style observations and numeric weak checks. No
primary-app fallback occurs. The environment rollback journal is still
single-app only; combining graph scope with that journal is refused rather
than silently rolling back the wrong service.

Unknown companion transport or malformed model receipts latch STOP, including
unexpected Python transport exceptions after a possible mutation. A later call
cannot retry through a second companion path. Accepted final submission closes
the combined endpoint and Jev controller, even for local-only history calls.
An unchanged environment value is a read-only no-op and creates no rollback
entry. None of these local safety contracts proves live Docker acceptance or
general rollback of files, data, topology or external effects.

The workflow's optional `--http-contract /fixed/http-contract.json` adds a
functional weak GET observation before inference and before final submit. The
operator supplies an explicitly public path, status, and optional body substring;
these are not copied from hidden checks. Both observations use the same scoped
controller allowance, with an optional fixed service for a graph. Truncated,
malformed, refused or unknown observations stop further sampling. Known HTTP
failure after injection is expected and does not prevent diagnosis/repair.

Offline preparation accepts `--http-contract '{"path":"/ready","status":200}'`
and copies that fixed contract into the immutable context. It never infers an
endpoint, service or expected body. The same actual packaged Stratus CLI
failed-first/repaired-second diagnosis test now includes this functional HTTP
observation around both stages. This remains one scoped GET observation, not a
load generator, Prometheus/Jaeger history, upstream workload oracle or hidden
repair verdict. No model retry or automatic rollback follows from weak failure.

The weak-oracle MCP companion and combined companion router expose the same
fixed HTTP observation as `weak_http` / `oracle_weak_http` only when the
operator supplies a fixed contract file. Calls accept no path/status/service
arguments. The actual Python MCP process, Go gateway, shared budget and runner
fixture confirms that running-state and numeric weak checks can pass while
HTTP fails, then observes the explicit second-attempt repair. Final independent
grading remains separate. Direct status and numeric oracle instances also
latch unknown evidence rather than allowing an accidental second sample to
erase it.

Unknown postflight evidence stops the staged workflow before final submission;
known unhealthy evidence may still be submitted for independent grading. The
combined router shares one STOP boundary across native calls and companions:
an unknown weak observation or companion-issued terminal submission cannot be
bypassed through another tool route, including local history/topology calls.

The shared Python controller channel now closes after a refused receipt,
unconfirmed transport exception or accepted terminal `submit`. It returns the
first refusal/submit receipt to its caller but dispatches no later action on
that channel. `submit_diagnosis` is nonterminal and leaves the repair stage
open. Value-free action telemetry observes the same terminal boundary; accepted
submission still requests independent grading, never implies repair success.
