# Dependency resource incidents through own-app onboarding

The public `korix incidents` catalog and own-app onboarding accept two explicitly pinned incident recipes:

- `dependency-network-isolation`, version `1`: detaches one declared nonprimary service from its isolated run network. `reconnect_service` may restore only the confirmed original network.
- `dependency-cpu-quota`, version `1`: applies the owner's explicitly selected bounded `key: cpu`, `value: "0.05"` quota reduction. `restore_service_cpu` restores only the confirmed original quota. Admission checks the reduction against the declared original CPU quota.

Both require explicit service repair scope, the relevant repair tool, `submit`, an expected failing business check, and a different preserved check. The same shared admission, fault confirmation, data/config/runtime constraints, final liveness, repair and restart checks apply. No target or repair parameters are inferred from source code. Data and restart probes remain explicitly selected by the owner.

Example incident block for an otherwise complete admitted own-app profile:

```yaml
incident:
  id: dependency-cpu-quota
  version: "1"
  target: db
  key: cpu
  value: "0.05"
  expectedCheck: records
```

For network isolation, select `dependency-network-isolation` and omit `key` and `value`. The expected check must demonstrably fail after injection. A CPU quota change alone is not evidence of a latency incident.

## Fidelity and evidence

These are inspired mechanisms, not SREGym reproductions. SREGym's network incident uses Kubernetes NetworkPolicy selectors and ingress/egress rules. Its CPU incident uses calibrated throttling, decoy limits, CFS statistics, workload and alert checks. Korix does not implement those semantics with these recipes.

The joined CPU and network native tests first execute the public onboarding CLI, then run local Python/LangGraph tools against actual local HTTP, TCP and SQLite processes. Successful repair, no repair, data corruption, accepted new rows and lost original-row cases retain the independent backing-row and runtime checks. Docker lifecycle, network detach and CPU quota observations are simulated in these tests, as are provider decisions. They do not prove real Docker resource effects or model diagnosis.
