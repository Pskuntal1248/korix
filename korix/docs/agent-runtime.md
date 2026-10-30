# Agent runtime contract

Current implementation: restricted stdin/stdout gateway serving get_env,
set_env, submit and llm; separate network-none container; controller-held model
key; native JSON tools/messages/call IDs; actual Python/LangGraph reference.
The new native path is fake-provider/backend tested. Earlier scripted Docker
plumbing was verified on the user's machine, not the new native/model path.
Shell/files/restart tools and diagnosis grading are not implemented. Remaining
sections describe the design rationale; see [Mode1 limits](incident-library.md).

## What SREGym does (read from its code, MIT)

- The agent is an external program registered in `agents.yaml`
  (`kickoff_command`, `kickoff_env`, `install_script`, `container_isolation`)
  and started by `sregym/agent_launcher.py`.
- It runs in a Docker container by default (`service/container_runner.py`):
  `--cap-drop=ALL`, `--security-opt=no-new-privileges`, CPU and memory caps.
  Its network is filtered so only the conductor API and tool server on the host
  are reachable. The default config uses host networking on Linux and
  `host.docker.internal` on macOS and Windows, and it can forward host
  credentials into the container.
- It learns the task from the conductor's HTTP API (`GET /get_app`,
  `GET /status`, `POST /submit {stage, solution}`) and reaches the cluster only
  through a filtered kubeconfig proxy. `agent_visibility_policy.py` hides the
  chaos tooling and load generators. The problem id is removed from the
  agent's environment.

## What Korix does differently, and why

SREGym's host networking and credential forwarding are choices for a
Kubernetes lab. Korix runs on a developer's own machine, so the agent gets less:

1. The agent never runs on the host. It runs in a container Korix creates,
   labeled with the run id so teardown finds it, on the run's labeled network.
2. No Docker socket, no host mounts, no `--privileged`, no host networking, no
   published ports. `dockercli.RunArgs` already refuses to build those.
3. Only the app is reachable, by its in-network name. The current address is
   read from the backend when the agent starts, after any recreation, so it is
   never a stale loopback port.
4. Egress to the internet is off by default. An agent that needs a model API
   needs an explicit, named allowance in the scenario. Model credentials are
   passed through the vault flow, never written to the scenario file.
5. Limits: CPU, memory, a pids cap and the `limits.agent` time. A timeout or an
   agent crash is an agent-class failure.

## Hidden boundary

The agent sees: the app's address, the declared tool allowlist, the app's own
logs and files through tools, and a task text if the scenario supplies one.

The agent does not see: the fault list and params, `expect`, the checks, the
scenario file, benchmark variants, other runs' results, the run labels, or the
controller's credentials. Checks always run controller-side against the app.
A tool that returns any of those is a bug. A fault's effect (a wrong env value
in the app container) is the app's real state and may be visible through
normal inspection, as `kubectl get deploy` is in SREGym.

## Tool gateway

The scenario's tool names (`shell`, `read_file`, `write_file`, `logs`,
`http_get`, `submit`) are served by a controller-side gateway the agent calls
over HTTP on the run network. The agent gets no Docker access. The gateway:

- runs `shell`/`read_file`/`write_file` as `docker exec` in the app container,
  `logs` as `docker logs`, and `http_get` against the app only;
- enforces the allowlist, output size and per-call time limits;
- writes every call to the ledger, with the agent's own text kept apart from
  controller records;
- accepts `submit` once per stage, like SREGym's stages. Mitigation is graded
  by the checks. A diagnosis stage needs a judge, which needs a model, and is
  not designed here.

## Proposed control plane for changing the app (not built)

The agent never gets Docker. Every change to the app goes through a fixed set
of gateway tools that the controller implements and logs. Label scope (acting
only on the run's labeled app container) is necessary, not sufficient. The
authority for a call is: a per-run bearer token held only by that run's agent,
the scenario's tool allowlist, bounded arguments, and a per-call deadline.

Implemented as pure code with unit tests, and exposed to nothing:
`internal/gateway` (tool names, allowlist policy, lexical path and size
checks, env redaction, audit lines that never contain env values or file
contents, per-run token). Everything below that executes anything is design.

- Address: a recreate keeps the container name and network, so the in-network
  name should still resolve. That is not proof an agent's open connections
  survive: they drop when the old container goes, and clients must reconnect.
  A shared run network also isolates nothing between the app and the agent; it
  only keeps both off the host network and away from other runs. Both claims
  need a live check before being relied on. Controller-side checks keep using
  the backend's current address.
- Files: `write_file` needs a writable place. The app root is read-only, so
  the only writable places are the scenario's `app.writable_paths` (empty
  tmpfs, noexec, size-capped, see decisions.md); with none declared
  `write_file` is refused with a clear error (implemented in the policy).
  Writable roots must be declared. The lexical rules reject relative paths,
  `..`, `//` and paths outside a root. They cannot see symlinks, so before any
  write the executor must resolve the real path inside the container and
  re-check it against the roots. Not built. Writes land in the declared tmpfs.
- Observed semantics of loss: any recreate (including `set_env`) discards the
  writable layer or tmpfs, so earlier file edits vanish. The tool result must say so
  ("container recreated; earlier file changes were discarded") rather than let
  the agent assume they persisted. `restart_app` (`docker restart`) keeps the
  layer and env.
- Config: `get_env` returns the CURRENT env with credential-looking values
  masked and Korix variables removed. This reduces accidental leakage only. An
  agent with `shell` or `read_file` can read `/proc/1/environ`, so real
  credentials must not be in the app. The agent sees the app's actual state,
  never the scenario's fault params. If the faulted key itself looks like a
  credential it is masked, and the agent cannot diagnose it through `get_env`
  (a known tension, not solved).
- `set_env` changes the CURRENT configuration: the running container's env
  plus the one requested change. It never rebuilds from the base spec, so it
  cannot erase the injected fault as a free reset, and it hands the agent no
  oracle. The immutable baseline spec stays with the controller. There is no
  agent-facing reset. `Reset` is controller-only.
- Power: arbitrary file write plus restart is already strong even without a
  Docker socket. Bounds: writable roots, command length, write size, output
  size, a per-call deadline, a per-run token and a call budget.
- `app.restart` (`no` default, `on-failure`) is DESIGN ONLY. Whether a Docker
  restart policy brings the app back after Korix's host-side `docker kill` or
  `docker stop` is a Docker behavior that has not been observed here, so no
  self-recovery claim and no implementation until a live test shows it.
- Audit: every gateway call goes to the ledger through `gateway.Audit`.

Grading is unchanged and independent: the controller runs the checks against
the app, and a tool call that claims success proves nothing.

## Still open

- Whether `set_env` should be limited to keys already present or declared by
  the scenario, so an agent cannot add arbitrary variables to pass a check.
- `shell` as exec in the app container gives the agent only what the app image
  has. Distroless images have no shell. That is a limit, not a bug.
- Agent images: who builds them, and how the Python runtime and dependencies
  get in without network egress. SREGym pre-installs tools through a volume
  before applying network limits (`prepare_agent_tools`).
- Isolation between benchmark trials needs fresh app state, which `Reset` does
  not provide (configuration only). A writable layer helps here, but data
  volumes (`app.data`, still refused) do not.
- A diagnosis stage needs a judge, which needs a model call and explicit
  authority. Not designed here.

## Not claimed

Nothing here is implemented or tested. The Docker flags above are a plan, not
verified behavior.


## Status of the control plane (after the first implementation batch)

Built and unit/fake tested (NOT yet run on real Docker; nothing here is a
claim about isolation until that gate runs):

- `dockercli.AgentRunArgs`: the agent container shape. Read-only root, one
  64 MB noexec tmpfs at /work, `--cap-drop ALL`, `no-new-privileges`, pids and
  memory limits, non-root numeric uid, `--network none` unless a user-defined
  network is named, no mounts, no devices, no Docker socket. There is no field
  to loosen any of these. A credential goes in by environment NAME only
  (`-e NAME`, value from the docker CLI's own environment) so it is not in
  argv; it is still visible to `docker inspect`.
- Transport decision: a PRIVATE STDIN/STDOUT PIPE (`docker run -i`), one JSON
  line per call, no token because the pipe belongs to this run's agent alone.
  Why not a host listener: Docker's Desktop docs name `host.docker.internal`
  for container-to-host traffic but do not say whether a listener bound to
  127.0.0.1 is reachable or whether the container could then also reach other
  loopback services on the host; that is unverified, and binding 0.0.0.0 would
  expose the gateway to the LAN. The pipe avoids the question. Cost: an agent
  that needs the network (a model API) cannot run this way yet, and that
  needs its own egress decision (not built, not decided).
- `gateway.Server`: serves `get_env`, `set_env`, `submit` (other tools answer
  501, and the CLI refuses a scenario listing them). Same policy, per-call
  deadline, size bounds, serialisation and audit over HTTP (token) and stream.
  `get_env` is default-deny on names AND values: only variables listed in
  `agent.visibleEnv` are shown; the rest are only counted. (A name can itself
  be information, so unlisted names are not shown.) The `@` guard on a shown
  value is a cheap URL-credential check, not credential protection: opt in only
  names whose values are safe for the agent to read. The fault's params, the
  checks and the baseline are never sent. Tool failures tell the agent only
  that the call failed; the cause (docker output, paths) goes to the operator
  audit. A per-run call budget (`agent.maxSteps`, default 100, malformed and
  refused lines included) bounds set_env recreate loops.
- `Backend.Env` / `Backend.SetEnv`: built from Korix's own record of the
  container's current config (base plus every applied change), NOT from
  `docker inspect`, so image- or host-inherited values are never pulled into
  the agent view, and an injected fault is kept unless that exact variable is
  overridden. There is no agent-facing reset; Reset is controller-only.
- `agenthost.StreamHost` (a `runner.Agent`): starts the container, serves the
  pipe, ends on submit, agent exit, or the phase deadline, always removes the
  container and ends access. Agent exit without submit is an agent failure; a
  gateway or launch failure is an environment failure (unscored).
- `korix run` runs `custom_fault` with an agent only when `agent.runtime:
  command` plus `agent.build` (the agent never runs on the host). The agent's
  stderr goes to `agent-stderr.log` in the output dir: untrusted local
  diagnostics, not in result.json. The gateway audit goes to
  `gateway-audit.log` (names and sizes, never values).
- `test/agent-e2e`: a scripted agent (no model) that repairs an env fault
  through the gateway and prints isolation probes to stderr. It tests plumbing
  and container flags, not agent intelligence.

Still unverified until a real run: that every container flag takes effect, that
the stdin/stdout channel behaves under a real `docker run -i`, that the app
recreate keeps the agent's view and the controller's checks consistent, and
what the container can and cannot reach.

Reviewed after the first batch (independent pass), and what changed:
- Submit versus an in-flight change: calls are serialised under one lock, so a
  submit waits for a running set_env; after submit every call gets 410. If the
  phase deadline fires mid-recreate, the run ends as agent_timeout and is not
  graded; teardown removes whatever exists. Not exercised against real Docker.
- Cleanup: removing the agent container is bounded; if the docker client does
  not exit afterwards it is killed. A hard kill of the Korix process leaves
  labelled containers behind (cleanup by label is the recovery path).
- Build trust: `agent.build` runs the project's own Dockerfile on the local
  Docker daemon (as `app.build` does). The agent can read its own image, so the
  agent build context may not be the project root (a `.env` there would be copied in).
- No token exists on the stream path; the agent's stderr is untrusted local
  text and not part of result.json.

## Model access: the `llm` tool (built, fake-tested only)

Status: unit tested against a fake provider and a local fake HTTP server. It
has never called a real provider and has not run on real Docker.

The agent container has `--network none`, so it cannot reach a model API and
never holds a key. Instead the agent calls the gateway tool `llm` with a
single `prompt`. Korix, in its own process, makes the HTTPS call and returns
the text.

- The operator fixes the endpoint, model and the NAME of the key's environment
  variable in `agent.llm`. The agent cannot choose or override any of them: an
  `llm` call with any argument other than `prompt` is refused.
- The key is read once from the Korix process environment. It is not in the
  scenario, the agent environment, argv, the audit log or result.json.
- Endpoint must be https without credentials. Redirects are not followed (a
  redirect could carry the key elsewhere). No retries: a 429 or error ends
  that call. Provider error bodies are not echoed to the agent or the audit.
- Bounds: prompt bytes, reply bytes, tokens per reply (`maxTokens`), calls per
  run (`maxCalls`, default 20), the total call budget (`maxSteps`), and the
  per-call deadline. No call is accepted after `submit`.
- The audit records only the prompt's size. Error causes in the operator audit
  pass through a best-effort scrub (`gateway.Scrub`) that can miss unusual
  secret shapes.

What this does not do. Pinning the destination does not stop the agent putting
information into its prompts: whatever it reads (get_env output, its task) can
be sent to the provider. Decide what goes into the scenario with that in mind.
Using a provider also means its quota, billing and data policy apply; Korix
does not check them. `test/agent-llm/` holds a reference agent that has no
repair logic (every action comes from the model's reply) and a scenario whose
endpoint is a placeholder that cannot resolve. The task text there states the
documented normal value of the setting, because without that a model could not
know what "fixed" means; that makes this a narrow demo, not a benchmark.

### Cost and privacy guard (fake-tested only)

`agent.llm` requires `inPricePerM`, `outPricePerM` and `maxCostUSD`; without
them Korix refuses to start (cost cannot be bounded). Before each call the
broker reserves a conservative worst case (prompt bytes as tokens, the full
`maxTokens`, at the configured prices) and refuses the call if the spent total
plus that would pass `maxCostUSD`. Calls run one at a time. A reply with no
`usage.cost` stops all further calls; actual provider-reported cost is summed.

Each request also carries `provider.data_collection: "deny"` (no opt-out) and
`provider.max_price` set to the configured prices and a per-request price of 0 (so endpoints that add a per-request fee are refused; documented, not observed), so the provider is asked to
refuse endpoints that cost more or collect data. OpenRouter documents that a
request with no eligible provider returns an error
(https://openrouter.ai/docs/agent-sdk/typescript/models/providerpreferences).
`agent.llm.provider` optionally pins one provider slug with no fallbacks.

What this does not guarantee: the prices are copied by the operator and not
checked; reasoning tokens billed beyond `max_tokens` and
price changes are not covered; OpenRouter's data policy tags are "not a
definitive source". The cap is an application limit, not a hard guarantee. A
key-level credit limit set in the provider account is a separate defense and
has not been set or read.

## Durable private terminal artifacts

The CLI's terminal `result.json`, incident manifest and application plan now use
the same private atomic publication as other evidence: create a 0600 temporary
file in the output directory, write, fsync, close, rename and sync the directory.
A final-result publication failure exits unscored and does not print PASSED,
even when the engine and cleanup finished successfully. Existing journals remain
available; failure is not replaced with invented completion. Run output reuse is
still refused by the separate ownership/lock checks.

Tests kill a separate process repeatedly publishing a large terminal artifact,
then reopen a complete 0600 JSON result through inspect-run. Other tests cover a
permissive existing output directory, an existing symlink destination whose
outside target stays unchanged, refused directory replacement, temporary-file
cleanup on ordinary errors, and CLI final-publication failure after teardown.
This verifies process-death atomicity on the test filesystem, not power-loss
survival, daemon/host recovery, protection against malicious parent-directory
replacement or a complete transaction across all evidence files. A killed
writer may leave a private unfinished temporary file; it is not terminal proof.
