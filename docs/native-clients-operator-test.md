# Native client operator test

Implementation checkpoints are local scripted tests, not a claim of real Docker
or provider acceptance. The user supplies their Docker host and OpenRouter key.
Never place keys in a scenario, image, command argument, ZIP, log or artifact.

## Financial and runtime policy

Developer-test keeps its old small safety ceiling. Product operator-run requires
an explicit owner/project/profile approval with aggregate USD, calls, tokens,
steps and deadline. It does not inherit a developer-test allowance. A scenario
is configuration, not spending permission. Retries and capability probes consume
the same experiment ledger. Unknown billing closes the allowance; do not retry
under a fresh identity to evade that stop.

## Claude Code

Use an operator-provided unmodified official Linux x64 executable under applicable
vendor terms. The offline package builder takes its explicit SHA256 and an
immutable compatible Python base image. No Claude subscription credentials are
used. Claude's provider credentials stay in the controller.

```sh
PYTHONPATH=agents python3 -m korix_adapter.claude_package \
  --binary /absolute/operator/claude --sha256 OPERATOR_VERIFIED_SHA256 \
  --catalog /absolute/tools.json --base python@sha256:OPERATOR_PIN \
  --destination /new/claude-context --reply-tokens REVIEWED_REPLY_LIMIT
```

The generated context is built locally with Docker and selected as the scenario's
agent build. The image must run under Korix's isolated agent host, not be started
with direct provider access. Use full-client native envelope, operator-run and
sregym-claudecode product profile. Explicit agent.llm.nativeMessages fields:
contextTokens, maxOutputTokens, cacheWritePricePerM, rawQuery, beta and version.
Model context/output fields must match the reviewed native fields. Rawquery and
beta must match this exact official client version, not a guessed generic list.
Current model context, long-context/cache/reasoning rates and route compatibility
must be independently reviewed for the user's chosen provider before spending.
No default prices or financial allowance are created by the builder.

The controller adds fixed Anthropic/no-fallback provider routing and max prices.
Raw native messages, tools and content survive; it does not translate to OpenAI
chat. Only the reviewed text/client-tool subset is admitted. Media, server tools,
unknown pricing dimensions and oversized requests refuse. Response framing and
receipt metadata are checked before output. A generation-ID receipt must match
the request/model/provider and contain supported measured cost. The entire
reserved token bound remains consumed where cache/reasoning inclusion is unproven.
Private bridge body/envelope/response bounds can refuse long histories rather
than truncate them. A local MCP submit is deferred until clean client exit after
all final Messages calls settle, then one controller submission requests grading.

Locally verified with actual pinned Claude2.1.314: configured Go broker, gateway,
private pipe, supervisor, launcher, native bridge and injected receipt transport
under an isolated kernel network. Cases: submit, in-memory repair, unknown receipt
STOP, insufficient funds before forwarding. No paid request was made. Docker,
current vendor access/terms and real-provider behavior remain user acceptance.

## Stratus

The exact pinned SREGym graph/diagnosis/mitigation driver functions are loaded with
explicit Docker-native ports. No Kubernetes is used. Supply the reviewed source
and hash-locked offline dependency wheels. Builder switches:

- --actual-driver --validate-retry --http-contract JSON
- --controller-lifecycle with benchmark_status in the catalog
- --capability-preflight to bill fixed text/tool probes inside the shared allowance
- --source-editable-paths JSON and --controller-output-bound for small source undo
- --graph-service app for declared graph env/config keys and fixed public checks
- --thresholds JSON for disclosed numeric Docker weak observations

The tool catalog is generated from the same controller allowlist. Native graph
key changes need matching get_service_env/get_service_config tools for exact
readback. These reads reveal only explicitly writable non-secret keys. Undo is
LIFO with drift checks; unknown effects stop, and source undo requires a rebuild.
No arbitrary reset or hidden grader result is available. Public HTTP/status and
metrics are weak observations, not independent repair verdicts.

Prometheus/Jaeger reads require admitted run-owned telemetry graph services in
agent.telemetry.prometheusService and agent.telemetry.jaegerService and both IDs
in agent.allowedServices. Their instruments/data must already exist. Tools are
get_metrics, get_traces, get_services, get_operations, get_dependency_graph.
Only fixed native read API paths are used. Query/lookback and complete JSON output
are bounded. External hosts, credentials, redirects and truncated data refuse.
This does not automatically deploy instrumentation, create history or expose
upstream MCP endpoints.

Remaining implementation limits: arbitrary data/image/network/CPU rollback is
not supplied by these journals. Existing controller data recovery tools remain
separate narrowly scoped one-shot actions. Full upstream Kubernetes environment compatibility and unrestricted rollback
must not be inferred from these Docker-native ports. See stratus-source-map.md
for exact active-source capability mapping and deliberate platform boundaries.

## One offline selector, Stratus default

Prepare with `PYTHONPATH=agents python3 -m korix_adapter.client_package --config
/path/config.json`. No --agent selects full actual-driver Stratus, not the base
reference graph. `--agent claudecode` explicitly selects official Claude. Examples
examples/stratus-package.json and examples/claudecode-package.json contain required
operator paths/digests and are intentionally not executable until replaced. No
silent fallback occurs. Model/provider and financial allowance remain separate.
Use `korix agent-catalog scenario.yaml > /private/tools.json` to export the exact
controller allowlist/schema without execution, then build the offline context.
The handoff includes the exact Stratus source subset and hash-locked wheels at
third_party/stratus/source and third_party/stratus/wheels, including source/license and wheel
license metadata. Run preparation from the repository root or replace these with
absolute paths. Supply a compatible immutable base image already available to
Docker. No network package installation occurs in the generated Dockerfile.

## First operator runtime sequence

1. Build the Korix binary with `go build -o bin/korix ./cmd/korix`. Run `make
   check` and `cd agents && python3 -m unittest discover` for local checks. Optional
   integration tests need their exact source/runtime environment variables.
2. Use your own app scenario (the existing examples/test fixtures are not your
   production app). Set the agent runtime to command and build context to the
   generated subdirectory, never the project root. Entrypoint is
   `python3 /opt/korix/launch.py`. Add llm plus explicit supported application tools.
3. Configure runScope: operator-run, nativeEnvelope: full-client and
   productProfile: sregym-stratus (or sregym-claudecode). Fill reviewed
   modelContextTokens/modelMaxOutputTokens, maxTokens reply, maxCalls,
   maxTotalTokens and maxCostUSD. Set agent.maxSteps and limits.agent explicitly.
   These values must reflect your own approved test allowance; the examples do
   not choose or grant a new dollar budget. Claude additionally requires the
   nativeMessages fields described above and provider: Anthropic. Stratus uses
   the usual independently reviewed model/provider route.
4. Export the tool catalog using `bin/korix agent-catalog your-scenario.yaml`.
   Prepare the selected image context with the offline selector and build it
   through the scenario's configured build. No keys belong in the context.
5. Set OPENROUTER_API_KEY only in your local environment or private supported key
   file. Never paste it into the command, scenario or conversation. Inspect
   `bin/korix validate --project /your/app your-scenario.yaml` and `bin/korix plan
   your-scenario.yaml` before starting effects. Owner-local API workflows also
   require the project/profile-bound model approval, not a browser-supplied grant.
6. Start exactly the reviewed test with `bin/korix run --project /your/app --out
   /new/private/run-output your-scenario.yaml`. A new test is a new explicit
   decision, not an automatic retry after ambiguous billing. Inspect the recorded
   ledger and independent functional/data/restart checks, not the client's
   self-reported success or estimated cost.

Telemetry and graph scenarios additionally require admitted run-owned compose
services and public contracts. Do not test production data; use disposable app
fixtures and preserve-original data policy. A real failed request can still bill.
No automatic cancellation, paid retry or replenishment is implemented here.

## Supervisor process identity prerequisite

The supervisor requires Python's `os.waitid` with `WNOWAIT`, `WEXITED`,
`WNOHANG` and `P_PID`. It observes client exit without reaping, stops that
still-owned process group, then reaps the direct child once. This avoids sending
signals to a cached group ID after the original group may have disappeared.
Unsupported runtimes refuse before starting the client; they do not skip cleanup
or report a successful run. Linux Python 3.12 supports this path. For native Mac
supervisor checks, use a Python build that exposes these APIs (CPython 3.13 or
later); check the actual interpreter rather than assuming availability. This
requirement does not change the Linux/amd64 Python 3.12 agent image or authorize
any provider call.
