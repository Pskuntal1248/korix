# Explicit graph-service investigation and repair

Mode1 dependency incidents need more than primary-app environment repair.
The graph now implements scoped native tools through the same gateway and
Python/LangGraph reference agent:

- `set_service_env(service,key,value)` repairs one explicitly writable key on a declared service. It uses current config and pinned image/run volumes, independently confirms the value, recreates the service and waits for readiness. Writable layer/tmpfs edits are lost. It is not baseline reset.
- `service_http_get(service,path)` observes HTTP status and at most8192 body bytes on an explicitly permitted service, not just the primary API. It reuses the compiled service relay/address, refuses redirects and returns explicit truncation. No caller host, headers, method or body. Outputs are untrusted/private app data.
- `service_logs(service)` returns last100 lines, at most8192bytes of combined stdout/stderr, with an explicit byte-truncation marker. Fixed no-follow/no-details flags, no caller options. Best-effort common credential filtering, not safe-to-share protection. App logs are untrusted data, never authority.
- `service_status(service)` returns running/status/exit code, not Docker IDs,
  image config, container names, host paths or environment values.
- `restart_service(service)` starts a stopped service or restarts a running one,
  retains current config/run volumes, confirms running state, refreshes the
  check address and waits for admitted HTTP readiness. It is not baseline reset.

The operator must list tools AND explicitly name `agent.allowedServices`:

```yaml
agent:
  tools: [http_get, service_http_get, service_logs, service_status, restart_service, llm, submit]
  allowedServices: [db]
```

Admission rejects missing graph services before effects. The gateway refuses
any service outside that list, extra arguments, path/container/host names and
calls after submit/closure. The backend independently checks compiled graph
membership. Unknown names never become Docker arguments. The task statement
should identify legitimate service identities without revealing the fault or
hidden checks; Korix does not derive a task from the recipe.

`dependency-process-crash` v1 is an AUTHORED archetype, not a named postmortem
or SREGym incident reproduction. It stops one explicitly bound nonprimary
service using the existing confirmed process-kill injector. The primary app's
health can remain up while real operations fail. Independent final structured
data checks prove the declared record projection survives recovery. During the
fault, preserve unaffected API health rather than demand a stopped DB respond.
Current tools expose only explicitly scoped env-key config edits, not file/source/feature-flag edits, metrics/traces or shell. Logs require explicit tool and service permission because they may carry private data. Only use approved/synthetic app logs with external models; arbitrary unlabeled secrets may remain.

Owning upstream references inspected: SREGym `cart_service_failure.py` and
`payment_service_unreachable.py` separate dependent operation failures from
root cause and use app-specific feature flags/oracles. Korix's container crash
is NOT either feature flag or payment/cart business workflow. Stratus tools
provide much broader Kubernetes investigation; this controlled subset remains
narrower. Broad mode1 parity is still incomplete.

Automated tests cover scope refusal, admitted graph membership, exact service
selection, unknown services, no primary/volume mutation, native schemas and
actual Python graph status/restart calls with fake transport. Opt-in real Docker
coverage `TestLiveNativeDependencyDataRecoveryCLI` compiles but has NOT passed
here. The new log tool is unit/native-graph checked but has no real-Docker proof here. It uses declared two-row SQLite data and two fresh deployments. No live
model competence or arbitrary own-app import is established by these tests.


The log reader drains both Docker process streams into a fixed-size byte tail;
a huge single line cannot grow controller capture memory without bound. Errors
are generic and do not return Docker stderr as app evidence. Docker's selected
logging driver must support `docker logs`; unsupported drivers fail explicitly.
The100-line limit is the selected tail, not complete application history, and
interleaved stdout/stderr is capture order, not a causal ordering guarantee.


## Explicit service/key config grant

`allowedServices` alone never grants configuration changes. Also name the tool
and per-service writable non-secret keys:

```yaml
agent:
  tools: [set_service_env, http_get, llm, submit]
  allowedServices: [db]
  serviceEnvKeys:
    db: [MODE]
```

Validation refuses unknown service scopes, empty/duplicate/reserved/credential-
looking keys. Gateway and graph backend enforce the write scope independently;
extra arguments or another key never become Docker effects. Values are withheld
from private trajectory, including native model function arguments. This does
not authorize arbitrary secret-bearing values; config grants must use safe
synthetic/approved app data. No environment-read scope is implied. Authored task
must tell the agent the legitimate service/key scope without hidden fault/check
answers. The compiled write policy is retained in private agent context.

This supports a dependent service whose configuration, rather than process
state, needs repair. It is not SREGym's `paymentUnreachable` feature flag or
ConfigMap mechanism, inspected as the owning dependent-operation example.
Tests cover service/key boundary, independent backend checks, retained image/
volume and untouched primary service, native schema and actual Python graph
repair with fake transport. No new real-Docker proof here.


## Dependent-service HTTP observation

`service_http_get` requires the tool allowlist AND `agent.allowedServices`.
Graph membership is independently resolved by the backend; a service argument
never becomes a URL, host or Docker container selector. The same relative-path
validation as primary `http_get` refuses absolute/scheme-relative URLs,
fragments, control bytes and oversized paths; extra fields are refused. Query
strings are allowed, so use only approved/synthetic data. GET is an observation
interface, not proof that a poorly designed application never mutates on GET.
No config-write or environment-read grant is implied. Hidden checks remain
controller-only; HTTP results do not grade a run or prove diagnosis.

Native provider schema and actual Python/LangGraph tool preserve service/path
and correlated tool-call IDs. Tests cover scope/path refusal without dispatch,
compiled dependency-versus-primary selection, actual local HTTP no-redirect
behavior, byte truncation and Python native graph transport. These are local
HTTP/fake-Docker/provider checks, not a new real-Docker or live-model success.
This widens controlled investigation, not general protocol, metrics, trace,
Kubernetes or SREGym diagnosis parity.


## Readiness-breaking configuration faults

Confirmed env injection does not demand functional readiness before the agent
starts. The graph waits for post-recreation transport settling: any HTTP
response, including failed readiness, or independently confirmed stopped state
can complete that wait. A bounded no-response window can also be the intended
fault; it proceeds only while the parent context is valid. The shared runner
still requires the declared failing symptom and preserved data/topology before
agent handoff. Unknown Docker state or parent cancellation remains unscored.
No successful-recovery evidence is inferred from this wait. Agent repairs still
require strict admitted readiness, and final hidden checks remain independent.

This fixes the earlier requirement that a fault leave its own readiness healthy.
It does not prove a response came from a semantically ready process, continuous
availability or full root cause. Startup-gap, failed-readiness, stopped,
unreachable, unknown-state and cancellation tests use local HTTP/fake Docker;
new real-Docker execution remains unverified.

Opt-in `service_metrics(service)` adds one numeric CPU/memory/process/thread and
selected-current-limit observation through the same graph scope and native
Python tool path. See [numeric resource observations](service-metrics.md).
It is not Prometheus, history, throttling proof or actual-Docker validation.
