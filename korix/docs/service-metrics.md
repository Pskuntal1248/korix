# Scoped numeric service resource observations

`service_metrics(service)` is an opt-in read-only tool for an explicitly allowed
graph service. Declare it in `agent.tools` and the service in `allowedServices`.
It uses the same native broker schemas, gateway, Python/LangGraph tool and
private action/trajectory evidence as existing service observations. It does not
reveal hidden baseline limits, expected symptoms or the injected fault label.

The controller resolves the admitted service itself, reads only selected current
numeric limits/state and run/managed labels, then pins the stats request to the
observed immutable container ID. One fixed `docker stats --no-stream --no-trunc`
request returns CPU percent, memory usage and processes/threads. The response ID
must match. The agent receives numbers, selected current configured limits,
timestamp and interpretation caveats, never raw inspect, labels, container ID,
name, environment, mount path or daemon-selected error text. The agent cannot
supply a PromQL expression, hostname, URL, Docker ID, shell command or flags.

Production subprocess output is drained with bounded retention. Oversized,
malformed, stopped, wrong-owner, missing/zero limits and wrong-ID samples fail,
not fabricated zeros. No automatic polling, background collector or provider
call is created. Gateway call deadlines bound the one-shot request. Each tool
call consumes the existing call budget; repeated observations require new calls.

These are sequential point-in-time observations, not an atomic limit/usage
snapshot, load profile, sustained latency/throughput measurement, Prometheus
integration, cgroup throttling counter or diagnosis verdict. CPU percent can
exceed100 on multicore systems; low usage does not rule out CFS throttling.
Docker CLI memory on Linux subtracts cache and its human-readable unit values
are rounded. The configured memory limit and stats-reported limit are returned
separately. Process count includes kernel threads. Do not infer transaction or
application correctness from a numeric resource sample.

Tests verify controller target selection/identity binding, malformed and bounded
capture, native argument/schema validation and gateway service scope. The actual
Python CPU-incident integration starts at own-app onboarding, observes the
reduced quota through this tool, repairs and independently grades HTTP/data and
runtime preservation. Docker responses are simulated; this is not actual Docker
stats execution or external-model competence evidence.

Sources actually inspected:
- https://docs.docker.com/reference/cli/docker/container/stats/
- SREGym at1793a738a9a9113ae7d44f9659970cac5cb2a66f,
  `clients/stratus/tools/prometheus_tools.py` (PromQL/native-tool observations) and
  `sregym/conductor/problems/cpu_throttling.py` (low usage can hide throttling).
Korix implements a smaller fixed numeric observation, not those systems.
