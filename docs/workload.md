# Bounded stage workload

The shared runner optionally samples app-specific, hidden HTTP checks at healthy
baseline and after repair. This is a low-rate sequential workload, not a stress
test. An HTTP200 health endpoint alone is not app correctness. Select actual
functional reads and declare body/status assertions appropriate to the app.

```yaml
workload:
  checks: [read-product, read-cart]
  samples: 3
  interval: 1s
```

Bounds:1..4 unique existing HTTP checks,2..10 samples,1..5s spacing and at most
20s total spacing. Request bodies, headers, POSTs, external origins and arbitrary
scripts are unavailable. GET requests must be safe for the synthetic test app;
HTTP method alone does not prove no side effect. The client never follows
redirects. Requests use the current run app address, refreshed each sample.

Each sample has a2s context deadline, uses one sequential attempt per selected
check and records those hidden verdicts. Up to40 requests per stage,80 total.
There is no concurrency or background traffic during fault injection and agent
repair. Expected disruption from allowed recreation is not scored as a workload
violation. Every baseline and post-repair sample must pass. This does not prove
uninterrupted availability between observations or under production traffic.

The entire baseline/grade phase deadline still applies. Budget enough time for
ordinary checks plus `samples * 2s + (samples - 1) * interval` in each phase;
request deadline is a bound, not expected latency. A phase timeout is unscored,
never an app pass. Baseline workload failure says the scenario/environment was
not ready and is unscored before agent actions. Completed post-repair workload
failure is an app failure. Observation infrastructure errors are unscored.
Results include `baseline_workload` and `repair_workload` with request/sample/
failure counts, elapsed time and bounded per-sample verdicts. Detailed expected
answers remain controller-only, never passed to agent/build contexts.

This contract applies through the shared runner across currently runnable modes.
Benchmarking still requires separate snapshot/reset/repetition orchestration.
Schema/data/fixtures and Compose remain unsupported. SREGym's application
workload lifecycle and steady-state baseline inspired this step; generated
traffic adapters, sustained telemetry, latency SLOs, controlled disruption
windows and continuous recovery-time measurement remain separate gaps.

Development tests use actual local HTTP servers but fake application backends.
No new real Docker evidence follows from those tests, and no external model is
called. The previously verified Docker native incident gate does not enable this
optional workload, so it must not be cited as workload runtime proof.
