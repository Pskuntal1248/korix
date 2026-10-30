# Declared dependency network isolation

Source guide: SREGym NetworkPolicyBlock creates a deny-all ingress/egress
NetworkPolicy for a running component. Its mitigation oracle checks rollout,
ready endpoints, connectivity and an actual frontend request path. Korix's
`network_isolation` is a narrower Docker mechanism: detach one declared
nonprimary dependency from this run's internal app network. It is NOT a
Kubernetes NetworkPolicy, directional link/firewall rule, DNS fault or host
network manipulation. It disconnects that dependency from all peers on the
selected network. No arbitrary network, host, port or policy body is accepted.

```yaml
faults:
- id: isolated-dependency
  type: network_isolation
  target: db
  expect: [read-operation]
```

Explicit graph admission is required. Primary/single-container targets and any
params are rejected. Controller reads current run/managed ownership labels on
both network and target container, requires the original attachment, disconnects
and independently confirms absence. A no-op disconnect is never Applied. An
unreadable state is infrastructure failure. Actual expected symptom is still
required before the agent starts; detach alone is not business-failure proof.

The agent needs both `reconnect_service` in tools and that service in
allowedServices. It can restore ONLY the controller-confirmed injected network
attachment with the compiled DNS alias, never attach an arbitrary network or
repair an unrelated attachment. No daemon socket/shell/host capabilities are
given to the agent. Ordinary teardown retains label-scoped resource ownership.
An operation returning success is not a claim of recovery without hidden checks.

## Invariants stay strict

The pre-agent fault-preservation stage compares every service's original selected
runtime projection, except the exact confirmed target's injected network
attachment may be absent. No image/resource/mount/isolation/other-network field
is ignored. This separate fault-only oracle cannot relax final grading. Final
grade uses the original strict projection and requires the network restored;
unchanged/unrepaired isolation fails even if an unrelated health endpoint passes.
Data verification remains unchanged at baseline, pre-agent and final boundaries.
This is a selected projection, not continuous/full network policy enforcement.

The authored `test/multiservice/network-isolation-scenario.yaml` joins the
native-port SQLite-backed dependency and configured HTTP API. API /health and
dependency process remain up while dependent /records fails. The local regression
runs actual Python API/DB/native-agent and SQLite oracle, with a loopback TCP
proxy simulating attachment. Two repairs, no repair, data corruption, allowed
new row and missing original cases run. Docker attachment/ownership/image/volume
responses remain fake. Gateway/native schema/scope, ownership, unknown state,
no-op command, parameter/target admission and unrelated invariant differences
have negative tests. This does not prove actual Docker disconnect/reconnect
behavior or live model competence.

`TestLiveNativeNetworkIsolationCLI` is in the optional Docker gate. It requires
two fresh deployments, expected symptom, native repair calls, pre-agent/final
DB and runtime verdicts, actual image IDs and cleanup. It compiled but has not
run here. Current real runtime evidence remains the earlier single synthetic
user-run case. No SREGym parity or broad app import claim follows.

Source inspected in actual SREGym checkout at 53c03e:
`sregym/conductor/problems/network_policy_block.py` and
`sregym/conductor/oracles/network_policy_oracle.py`.
