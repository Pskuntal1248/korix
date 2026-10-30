# Stratus Docker adaptation source map

Pinned SREGym source: ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d.
This is a source-led Docker adaptation, not a claim of Kubernetes compatibility.

| Source capability | Korix implementation | Boundary or divergence |
|---|---|---|
| BaseAgent graph/state/tool node | Exact hash-pinned source loaded by stratus.py | Controller model and tool ports replace vendor/Kubernetes imports. One complete tool call at a time; unknown/truncation stops. |
| diagnosis_with_localization_task_main | Exact function via stratus_driver.load | Docker-specific prompts and explicit component/cause submission, not cluster namespace truth. |
| diagnosis summary | Pinned summary helper via stratus_summary | Every detached summary uses same broker/allowance. Callback usage stays unknown, never zero. |
| mitigation_task_main | Exact function via stratus_driver.load | Source none/naive/validate branches, 20steps/stage,10attempts,1800s shared wallclock. Explicit owner allowance can stop sooner. |
| f_submit_tool | Local mitigation completion, actual terminal submit after driver | No repair verdict is implied. Step-limit force submit refuses rather than manufacture completion. |
| perform_rollback | Exact pinned source loop | Inverse operations from Docker-native journals replace rollback_command MCP. Unknown outcome stops, not catch-and-retry. |
| safe kubectl dry-run/inverse stack | Visible-env, graph env/config, small source candidate journals and mixed global LIFO | Exact readback and drift protection; source deployment requires rebuild. No arbitrary shell/kubectl. No generic data/image rewind invented. |
| read-only kubectl | app/service status, logs, numeric metrics, exact permitted config/source reads | Only admitted resources/keys/files. No host/container selector or hidden grader. |
| Prometheus get_metrics | Fixed run-owned Prometheus instant-query native API | Explicit admitted telemetry service. No external URL or unbounded/truncated data. |
| Jaeger get_traces/services/operations/dependency_graph | Fixed run-owned native Jaeger APIs | Trace limit20/lookback1..60min; bounded complete JSON. Instrumentation/history must exist. |
| wait_tool | Controller deadline-bound wait0..120s | String transport for numeric argument. No sleeping beyond experiment deadline. |
| ClusterStateOracle | Docker app/service status/health weak oracle | Pods/readiness mapped to admitted container state, not Kubernetes topology. |
| AlertOracle | Exact pinned class with get_alerts controller read | Same30sbuffer/120ssilence/10spoll/300sgrace, shared deadline. Explicit public namespace label. No kubectl exec or hidden fault selector. |
| validate_oracles | Driver fixed public status/HTTP/optionalmetrics/alerts | Public observations only; independent functional/data/restart checks remain final. Unknown stops instead of speculative submit. |
| workload oracle | Pinned driver has it commented out | No missing active default branch. Korix separate workload/evaluation remains independent. |
| wait_for_stage_switch | Exact pinned helper + stage-only controller receipt | Controller diagnosis acceptance drives transition. No external conductor. Unknown/regression stops. |
| starts at mitigation / already done | Driver branches skip unnecessary stages | No inferred diagnosis or mutation when done. |
| capability preflight | Exact pinned source two-call probe via fixed controller modes | Opt-in execution inside claimed allowance, never an import/build side effect. |
| save_combined_trajectory and CSV | Exact trajectory function, private fresh directory, aligned scalar/list statistics | Raw private messages not shared. Client statistics are not billing totals; authoritative ledger covers all calls. |
| usage/cost callbacks | Controller ledger + broker usage evidence | Native full token reservation retained where cache/reasoning inclusion unverified. Do not call reserved tokens measured. |
| upstream global pandas/main/filesystem bootstrap | Docker-native driver main/offline package | Orchestration, CSV and source helper semantics mapped explicitly; not running upstream main wholesale. |

Default intended agent is Stratus. Selection alone is not a financial allowance,
a container build, provider access or a claim of host acceptance. Other client
families remain explicit alternatives, not silent fallback implementations.

Platform boundaries: Kubernetes commands/resources/namespaces and arbitrary
shell are excluded by the no-Kubernetes architecture. One-shot data recovery,
replay, CPU/network restoration tools have independent controller contracts;
they are not admitted to reversible Stratus retry catalogs because undoing them
could corrupt accepted data or reintroduce faults. Adding a new mutation requires
an exact inverse/readback contract or an explicit non-retrying workflow. These
are deliberate safety boundaries, not a claimed unlimited rollback system.

Source references:
- https://github.com/SREGym/SREGym
- https://raw.githubusercontent.com/SREGym/SREGym/ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d/main.py
Source files and SHA256 checks are carried in the adapter and wrapper inventory.

Pinned primary source links verified during this continuation:
- https://raw.githubusercontent.com/SREGym/SREGym/ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d/clients/stratus/configs/mitigation_agent_config.yaml
- https://raw.githubusercontent.com/SREGym/SREGym/ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d/clients/stratus/stratus_agent/driver/driver.py
- https://raw.githubusercontent.com/SREGym/SREGym/ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d/mcp_server/kubectl_server_helper/kubectl_cmd_runner.py
- https://raw.githubusercontent.com/SREGym/SREGym/ddc33f5ebc4c89b9ed34aa4eb70ae60e2153e96d/clients/stratus/weak_oracles/alert_oracle.py
