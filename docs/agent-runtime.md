# Agent runtime contract (design only, nothing implemented)

Status: a design. No code exists for it, no agent has been run, and none of it
has touched Docker. `korix run` refuses every mode that needs an agent.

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

## Open tensions (decide before building)

- The backend runs the app container read-only, so `write_file` could not
  change anything. Fixing a config or code fault needs a writable app
  filesystem, or a declared writable path. That is a backend and schema
  decision, and it affects how faults are recreated.
- No restart policy exists, so an agent cannot bring a stopped app back with
  exec alone. A gateway `restart` tool or an explicit `app.restart` setting is
  needed. It also decides whether resilience mode can ever observe recovery.
- `shell` as exec in the app container gives the agent whatever tools the app
  image has. Distroless images have none. This is a limit, not a bug.
- Agent images: who builds them, and how the Python runtime and its
  dependencies get in without network egress. SREGym pre-installs tools through
  a volume before applying network limits (`prepare_agent_tools`).
- Isolation between benchmark trials needs fresh app state, which `Reset` does
  not provide (configuration only).

## Not claimed

Nothing here is implemented or tested. The Docker flags above are a plan, not
verified behavior.
