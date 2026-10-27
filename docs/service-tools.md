# Explicit graph-service investigation and repair

Mode1 dependency incidents need more than primary-app environment repair.
The graph now implements two scoped native tools through the same gateway and
Python/LangGraph reference agent:

- `service_status(service)` returns running/status/exit code, not Docker IDs,
  image config, container names, host paths or environment values.
- `restart_service(service)` starts a stopped service or restarts a running one,
  retains current config/run volumes, confirms running state, refreshes the
  check address and waits for admitted HTTP readiness. It is not baseline reset.

The operator must list tools AND explicitly name `agent.allowedServices`:

```yaml
agent:
  tools: [http_get, service_status, restart_service, llm, submit]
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
Current tools do not expose service config edits, logs/metrics/traces or shell.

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
here. It uses declared two-row SQLite data and two fresh deployments. No live
model competence or arbitrary own-app import is established by these tests.
